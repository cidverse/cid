# CID-Server-Modus für GitLab

`cid app-server` rendert die GitLab-CI-Pipeline eines Projekts bei Bedarf. Statt die erzeugte `.gitlab-ci.yml` zu
committen (was `cid app-run` macht), committet ein Projekt eine kleine Bootstrap-Datei, deren `include:remote` auf den
Server zeigt. GitLab holt die gerenderte Pipeline jedes Mal vom Server, wenn es eine Pipeline anlegt.

```
GitLab (pipeline creation)
  └─ include:remote GET https://cid.example.com/v1/gitlab/<project_id>/<source>/<ref>/gitlab-ci.yml
       └─ cid app-server
            ├─ looks up the project live via the GitLab API (access checks)
            ├─ S3 cache hit  → return cached pipeline
            └─ cache miss    → clone, plan, render (dry-run, never commits) → store in S3 → return
```

Vom Server gerenderte Pipelines sind **eigenständig**: Sie brauchen die `.cid/`-Dateien nicht, die `cid app-run`
committet.

- Das CID-Installationsskript (Prüfung von Checksumme und GPG-Signatur) ist inline in `default.before_script`
  eingebettet.
- Der Plan jedes Workflows ist als CI/CD-Variable `CID_PLAN_<WORKFLOW>` eingebettet (base64 von gzip-komprimiertem
  JSON, wenige KB), und Jobs führen `cid plan execute --plan-env CID_PLAN_<WORKFLOW> --step <step>` aus.

Jobs führen also genau den Plan aus, den GitLab über das Include bekommen hat, und Runner kontaktieren den Server nie.
Von `cid app-run` erzeugte Workflows (committete `.gitlab-ci.yml`) bleiben unverändert.

## Voraussetzungen {#requirements}

- Eine GitLab-Instanz (gitlab.com oder selbst verwaltet), die den Server über HTTP(S) erreichen kann. GitLab holt das
  Include aus seinem eigenen Backend, nicht vom Runner. Für gitlab.com muss der Server aus dem Internet erreichbar
  sein.
- Ein GitLab-Access-Token für den Server (siehe [GitLab-Token](#gitlab-token)).
- Runner, deren Job-Image `bash`, `curl`, `sha256sum` und `gpg` bereitstellt (beim Standard-Image der Fall), um cid
  zu installieren.
- Optional, aber dringend empfohlen: ein S3-kompatibler Bucket für den Pipeline-Cache (siehe [S3-Cache](#s3-cache)).
- Ein TLS-terminierender Reverse Proxy vor dem Server. Der Server selbst spricht nur unverschlüsseltes HTTP.

## Server starten {#starting-the-server}

```bash
export GITLAB_SERVER="https://gitlab.example.com"
export GITLAB_ACCESS_TOKEN="glpat-..."
export CID_SERVER_PUBLIC_URL="https://cid.example.com"

# optional: S3 cache
export CID_STORAGE_S3_ENDPOINT="s3.example.com"
export CID_STORAGE_S3_ACCESS_KEY="..."
export CID_STORAGE_S3_SECRET_KEY="..."
export CID_STORAGE_S3_BUCKET="cidverse-cid"

cid app-server
```

Der Server lauscht auf `0.0.0.0:9056`. Die Adresse ist noch nicht konfigurierbar.

### Umgebungsvariablen {#environment-variables}

| Variable | Erforderlich | Standard | Beschreibung |
| --- | --- | --- | --- |
| `GITLAB_SERVER` | ja | – | Basis-URL der GitLab-Instanz, z. B. `https://gitlab.com`. |
| `GITLAB_ACCESS_TOKEN` | ja | – | Token für API-Abfragen und zum Klonen. |
| `CID_SERVER_PUBLIC_URL` | für `/v1/gitlab/bootstrap.yml` | – | Von außen erreichbare Basis-URL dieses Servers, ohne abschließenden Slash, z. B. `https://cid.example.com`. Wird zum Erzeugen des Include-Snippets verwendet. |
| `CID_STORAGE_S3_ENDPOINT` | für Caching | – | S3-Endpunkt als `host[:port]`, **ohne** `https://`, z. B. `s3.eu-central-1.amazonaws.com` oder `minio.internal:9000`. |
| `CID_STORAGE_S3_ACCESS_KEY` | für Caching | – | S3-Access-Key. |
| `CID_STORAGE_S3_SECRET_KEY` | für Caching | – | S3-Secret-Key. |
| `CID_STORAGE_S3_BUCKET` | nein | `cidverse-cid` | Bucket für zwischengespeicherte Pipelines. Er muss bereits existieren. |
| `CID_STORAGE_S3_REGION` | nein | automatisch erkannt | Region des Buckets, z. B. `eu-central-1`. Setze sie für AWS oder wenn der Store eine feste Region verlangt. |
| `CID_STORAGE_S3_USE_SSL` | nein | `true` | Auf `false` setzen für Endpunkte mit unverschlüsseltem HTTP. |
| `CID_STORAGE_S3_TLS_VERIFY` | nein | `true` | Auf `false` setzen, um für den S3-Endpunkt jedes TLS-Zertifikat zu akzeptieren (selbst signiert, private CA). Wirkt nur mit `CID_STORAGE_S3_USE_SSL=true`. Besser `SSL_CERT_FILE` verwenden, siehe [TLS mit privaten Zertifikaten](#tls-with-private-certificates). |
| `CID_RUNNER_TAGS` | nein | `saas-linux-small-amd64` | Kommagetrennte Standard-Runner-Tags aller Jobs. Auf einen leeren Wert setzen für keine Tags (beliebiger Runner). Siehe [Runner-Tags](#runner-tags). |
| `CID_RUNNER_TAGS_<STAGE>` | nein | `CID_RUNNER_TAGS` | Runner-Tags der Jobs einer Stage, z. B. `CID_RUNNER_TAGS_DEPLOY`. Leerer Wert = keine Tags. |
| `VCSAPP_AUTHOR_NAME` / `VCSAPP_AUTHOR_EMAIL` | nein | `vcs-app` | Git-Autor. Vom Server nicht verwendet (er committet nie), nur für `cid app-run` relevant. |

Die Variablen `CID_SERVER_*` für Timeouts und Limits stehen bei ihren [Flags](#flags).

Der S3-Cache ist nur aktiv, wenn Endpunkt, Access-Key und Secret-Key **alle** gesetzt sind. Fehlen einige, läuft der
Server ohne Cache und protokolliert eine Warnung.

### Runner-Tags {#runner-tags}

Der Standard-Tag `saas-linux-small-amd64` existiert nur bei den gehosteten Runnern von gitlab.com. Auf selbst
verwaltetem GitLab setzt du `CID_RUNNER_TAGS` auf die Tags deiner Runner oder auf einen leeren Wert, damit jeder Runner
die Jobs übernehmen kann.

Tags lassen sich pro Stage mit `CID_RUNNER_TAGS_<STAGE>` setzen, z. B. `CID_RUNNER_TAGS_BUILD` für größere
Build-Runner oder `CID_RUNNER_TAGS_DEPLOY` für Runner im Zielnetz. Die Stages sind `build`, `test`, `lint`, `package`,
`scan`, `publish` und `deploy`. Stage-Namen sind unabhängig von Groß- / Kleinschreibung, und Zeichen außer Buchstaben
und Ziffern entsprechen `_`. Ein Job nutzt die Tags seiner Stage, wenn sie gesetzt sind, sonst die Standard-Tags. Ein
leerer Wert bedeutet „keine Tags“; ein unbekannter Stage-Name wird ignoriert.

Dieselben Variablennamen wirken auf zwei Ebenen. Eine höhere Ebene überschreibt jeden Wert, den sie setzt, und behält
die übrigen:

| Ebene | Wo | Gilt für |
| --- | --- | --- |
| 1 | Eingebauter Standard `saas-linux-small-amd64` | Standard-Tags |
| 2 | Umgebung von `cid app-server` / `cid app-run` | alle Projekte |
| 3 | CI/CD-Variablen des **Projekts** (Gruppen- und Instanzvariablen werden nicht gelesen) | ein Projekt |

Beispiel: Der Server setzt `CID_RUNNER_TAGS=linux` und `CID_RUNNER_TAGS_DEPLOY=deploy`, und ein Projekt setzt
`CID_RUNNER_TAGS=gpu`. Die Deploy-Jobs dieses Projekts nutzen `deploy`, alle anderen Jobs `gpu`.

Eine geänderte Projektvariable wirkt mit dem nächsten Rendern, was mit dem S3-Cache heißt: nach einem
CID-Versionssprung oder nach dem Löschen des zwischengespeicherten Objekts (siehe [S3-Cache](#s3-cache)).

### Flags {#flags}

Ein auf der Kommandozeile gesetztes Flag gewinnt gegen seine Umgebungsvariable, die gegen den Standard gewinnt.

| Flag | Env | Standard | Beschreibung |
| --- | --- | --- | --- |
| `--render-timeout` | `CID_SERVER_RENDER_TIMEOUT` | `25s` | Wie lange eine Anfrage auf ihre Pipeline wartet, inklusive Cache-Abfrage. Danach scheitert die Anfrage mit `504`, das Rendern läuft aber weiter und füllt trotzdem den Cache. Halte den Wert unter dem 30-s-Include-Limit von GitLab (siehe [Timeouts](#timeouts)). |
| `--max-concurrent-renders` | `CID_SERVER_MAX_CONCURRENT_RENDERS` | `10` | Maximale Anzahl parallel gerenderter Pipelines. Cache-Treffer und Anfragen, die sich einem bereits laufenden Rendern anschließen, zählen nicht. |
| `--repository-cache-ttl` | `CID_SERVER_REPOSITORY_CACHE_TTL` | `60s` | Wie lange eine Projektabfrage (Metadaten und Zugriffsprüfungen) wiederverwendet wird, sodass zwischengespeicherte Pipelines ohne GitLab-API-Aufruf ausgeliefert werden. Ergebnisse „nicht gefunden“ / „nicht zugänglich“ werden ebenfalls zwischengespeichert, Plattformfehler nicht. Das Archivieren eines Projekts oder der Entzug des Maintainer-Zugriffs wirkt spätestens nach dieser Zeit. Ein negativer Wert schaltet den Cache ab. |
| `--render-failure-ttl` | `CID_SERVER_RENDER_FAILURE_TTL` | `60s` | Wie lange ein fehlgeschlagenes Rendern gemerkt wird. In dieser Zeit angelegte Pipelines bekommen den Fehler ohne neues Rendern, sodass ein kaputtes Projekt nicht bei jeder Pipeline klont und rendert oder Render-Slots belegt. Eine zwischengespeicherte Pipeline in S3 gewinnt weiterhin. Wird pro Prozess im Speicher gehalten. Ein negativer Wert schaltet es ab. |
| `--shutdown-timeout` | `CID_SERVER_SHUTDOWN_TIMEOUT` | `25s` | Obergrenze für ein geordnetes Herunterfahren, siehe [Herunterfahren](#shutdown). Halte den Wert unter dem Kill-Timeout deines Orchestrators (Kubernetes: `terminationGracePeriodSeconds`, Standard 30 s). |
| `--log-level` | – | `info` | `debug` protokolliert die angefragte Quelle / Ref, Cache-Treffer und warum ein Projekt abgelehnt wurde. |
| `--log-format` | – | `color` | Ausgabeformat der Logs. |

### Prüfungen beim Start {#startup-checks}

Der Server beendet sich mit einem Fehler, wenn:

- `CID_SERVER_RENDER_TIMEOUT` / `CID_SERVER_SHUTDOWN_TIMEOUT` / `CID_SERVER_MAX_CONCURRENT_RENDERS` keine positive
  Dauer / Ganzzahl sind oder
  `CID_SERVER_REPOSITORY_CACHE_TTL` / `CID_SERVER_RENDER_FAILURE_TTL` keine Dauer ungleich null ist,
- sich aus der Umgebung keine Plattform konfigurieren lässt (`GITLAB_SERVER` / `GITLAB_ACCESS_TOKEN` fehlen) oder
- S3 konfiguriert, aber nicht nutzbar ist: ein ungültiger Wert für `CID_STORAGE_S3_USE_SSL` /
  `CID_STORAGE_S3_TLS_VERIFY`, ein nicht erreichbarer Endpunkt, falsche Zugangsdaten, ein TLS-Konflikt oder ein
  fehlender Bucket. Die Prüfung hat ein Timeout von 15 s.

Bei Erfolg protokolliert er `Pipeline cache enabled` mit dem Bucket-Namen. Render-Arbeitsverzeichnisse
(`$TMPDIR/cid-app-*`), die älter als eine Stunde sind und von einem früheren Absturz oder einem abgebrochenen Rendern
übrig geblieben sind, werden beim Start entfernt.

### Herunterfahren {#shutdown}

Bei `SIGTERM` / `SIGINT` fährt der Server geordnet herunter, begrenzt durch `--shutdown-timeout`:

1. Er nimmt keine Verbindungen mehr an und wartet auf offene Anfragen. Jede Anfrage wartet höchstens
   `--render-timeout` auf ihre Pipeline.
2. Er lehnt neue Renders ab und wartet auf laufende, auch auf solche, deren Anfrage bereits abgelaufen ist. Ihre
   Ergebnisse landen trotzdem im Cache, und ihre temporären Verzeichnisse werden entfernt.

Wird das Timeout überschritten, werden laufende Renders aufgegeben, und der Server beendet sich mit einem Fehler. Ein
zweites Signal beendet den Prozess sofort.

## GitLab-Token {#gitlab-token}

Der Server liest Projekte, CI/CD-Variablen und Environments und klont Repositorys über HTTPS. Er pusht nie und öffnet
keine Merge Requests.

- **Scopes:** `read_api` und `read_repository` sollten ausreichen, weil der Server nur liest. Lehnt deine
  GitLab-Version das Auflisten der CI/CD-Variablen ab, verwende `api`. `cid app-run` (der committende Modus) braucht
  `api` und `write_repository`.
- **Rolle:** Der Benutzer des Tokens muss in jedem Projekt, das ausgeliefert werden soll, mindestens **Maintainer**
  sein, direkt oder über eine Gruppe. Der Server lehnt Projekte ohne Maintainer-Zugriff, archivierte und leere
  Projekte ab und antwortet für sie mit `404`. Das verhindert auch, dass jemand den Server beliebige öffentliche
  Projekte rendern lässt.
- Ein Group Access Token oder ein eigener Bot-Benutzer mit Maintainer-Rolle in der relevanten Top-Level-Gruppe
  funktioniert gut.

## S3-Cache {#s3-cache}

Jeder S3-kompatible Object Store funktioniert.

**Bucket:** Lege ihn vorher an; der Server legt ihn nicht an.

**Berechtigungen, die der Schlüssel braucht:**

| Operation | S3-Action | Verwendet für |
| --- | --- | --- |
| `HeadBucket` | `s3:ListBucket` | Prüfung beim Start |
| `GetObject` | `s3:GetObject` | Cache-Abfragen |
| `PutObject` | `s3:PutObject` | Speichern gerenderter Pipelines |

**Objekt-Layout:** ein JSON-Dokument pro Pipeline:

```
<bucket>/<cid-version>/<platform-id>/<project-id>/<branch>
e.g. cidverse-cid/0.6.0/gitlab-com/12345678/main
```

- `<platform-id>` ist der zum Slug gemachte GitLab-Hostname (`gitlab.example.com` → `gitlab-example-com`).
- `<branch>` ist derzeit immer der Default-Branch des Projekts.
- Fehlgeschlagene Renders werden nie in S3 gespeichert; sie werden nur im Speicher gemerkt, siehe
  `--render-failure-ttl`.

**Invalidierung:** Einträge werden nur durch eine neue CID-Version ersetzt, die ein neues Präfix verwendet. Pushes,
Änderungen an `cid.yml` und an CI/CD-Variablen werden **noch nicht** automatisch übernommen. Um ein erneutes Rendern
zu erzwingen, lösche das Objekt:

```bash
aws s3 rm "s3://cidverse-cid/<cid-version>/gitlab-com/12345678/" --recursive --endpoint-url https://s3.example.com
```

Alte `<cid-version>/`-Präfixe werden nie aufgeräumt. Füge eine Lifecycle-Regel hinzu (z. B. Objekte nach 30 Tagen
ablaufen lassen), um sie zu entfernen.

**Ohne S3:** Jede Anfrage rendert die Pipeline: ein vollständiger Klon plus Plan-Erzeugung. Parallele Anfragen für
dasselbe Projekt teilen sich weiterhin ein Rendern, danach wird aber nichts wiederverwendet.

### TLS mit privaten Zertifikaten {#tls-with-private-certificates}

Für Endpunkte mit einem selbst signierten Zertifikat oder einem einer internen CA gibt es zwei Wege:

1. **Der CA vertrauen (empfohlen):** Lass `SSL_CERT_FILE` auf eine PEM-Datei mit dem CA-Zertifikat zeigen. Der
   S3-Client fügt es dem Trust Store des Systems hinzu, und die Prüfung bleibt aktiv.

   ```bash
   export SSL_CERT_FILE=/etc/ssl/internal-ca.pem
   ```

2. **Prüfung abschalten:** `CID_STORAGE_S3_TLS_VERIFY=false` akzeptiert jedes Zertifikat. Der Verkehr bleibt
   verschlüsselt, aber der Server kann einen Man-in-the-Middle nicht mehr erkennen, und die S3-Zugangsdaten gehen an
   den, der antwortet. Nutze das nur in vertrauenswürdigen Netzen. Ist es aktiv, protokolliert der Server beim Start
   eine Warnung.

`CID_STORAGE_S3_TLS_VERIFY` betrifft nur die S3-Verbindung. GitLab-API-Aufrufe und Klone prüfen Zertifikate weiterhin;
für ein selbst verwaltetes GitLab mit interner CA verwende `SSL_CERT_FILE` / `SSL_CERT_DIR` (von Go unter Linux
berücksichtigt) oder füge die CA dem System-Store hinzu.

## Projekt einrichten {#project-setup}

Projekte committen die Bootstrap-Datei von `/v1/gitlab/bootstrap.yml` als `.gitlab-ci.yml`, und der Benutzer des Tokens
braucht Maintainer-Zugriff (siehe [GitLab-Token](#gitlab-token)). Die Schritte und die Einschränkungen der Include-URL
stehen unter [GitLab CI: Server-Modus](gitlab.md#server-mode).

## Endpunkte {#endpoints}

| Endpunkt | Antwort |
| --- | --- |
| `GET /health` | `{"status":"up"}` |
| `GET /v1/gitlab/bootstrap.yml` | Die Bootstrap-`.gitlab-ci.yml`. `503`, wenn `CID_SERVER_PUBLIC_URL` nicht gesetzt ist. |
| `GET /v1/gitlab/<project_id>/<source>/<ref>/gitlab-ci.yml` | Gerenderte `.gitlab-ci.yml` (Klartext). Immer `200`: Kann die Pipeline nicht geliefert werden, wird stattdessen eine [Fehler-Pipeline](#error-pipeline) zurückgegeben. |
| `GET /v1/gitlab/<project_id>/<source>/<ref>/state-gitlab.json` | Vollständiger Workflow-State. Nur zum Debuggen: Die Jobs nutzen die in der Pipeline eingebetteten Pläne. |
| `GET /v1/pipeline?project_id=<id>` | Vollständiges Ergebnis als JSON: Projekt, Branch, Erzeugungszeitpunkt, Workflow-State und alle erzeugten Dateien. |
| `GET /v1/pipeline?project_id=<id>&file=<path>` | Eine erzeugte Datei über ihren Repository-Pfad, z. B. `file=.gitlab-ci.yml`. |

Statuscodes (alle Endpunkte außer `gitlab-ci.yml`):

| Code | Bedeutung |
| --- | --- |
| `400` | `project_id` ist keine Zahl. |
| `404` | Projekt nicht gefunden, nicht zugänglich (kein Maintainer-Zugriff, archiviert, leer) oder unbekannte Datei. |
| `502` | GitLab-API-Abfrage oder Rendern fehlgeschlagen (Details im Server-Log). |
| `503` | Bootstrap angefragt, aber `CID_SERVER_PUBLIC_URL` ist nicht konfiguriert. |
| `504` | `--render-timeout` überschritten. Das Rendern läuft weiter; ein erneuter Versuch wird meist aus dem Cache bedient. |

### Fehler-Pipeline {#error-pipeline}

Ein fehlgeschlagenes Include zeigt nur GitLabs generisches `Remote file could not be fetched`. Kann `gitlab-ci.yml`
nicht geliefert werden (Projekt nicht gefunden / nicht zugänglich, Abfrage- oder Render-Fehler, Timeout, ungültige
Projekt-ID), antwortet der Server daher mit `200` und einer Pipeline mit einem einzigen Job, `cid-pipeline-error`, der
den Grund ausgibt und fehlschlägt. Der Job läuft für jede Pipeline-Quelle und nutzt das Standard-Image des Runners und
die Runner-Tags des Servers für die Stage `test` (Projekt-Überschreibungen sind ohne Rendern nicht bekannt). Die
Meldungen sind allgemein gehalten; Details stehen im Server-Log. Fehler-Pipelines werden nicht zwischengespeichert.

## Timeouts {#timeouts}

GitLab muss **alle** Includes einer Pipeline innerhalb von **30 Sekunden** auflösen. Eine langsamere Antwort lässt das
Anlegen der Pipeline scheitern.

- Das Standard-`--render-timeout` von `25s` lässt den Server mit einem klaren Fehler antworten (eine Fehler-Pipeline
  für `gitlab-ci.yml`, sonst `504`), bevor GitLab aufgibt. Setze es nicht über ~28 s.
- Ein kaltes Rendern (Klon plus Plan) eines großen Repositorys kann länger dauern. Die erste Pipeline nach einem
  CID-Upgrade oder für ein neues Projekt kann scheitern; das Rendern läuft trotzdem im Hintergrund zu Ende, sodass die
  nächste Pipeline aus dem Cache bedient wird.
- Cache-Treffer kosten nur eine GitLab-API-Abfrage plus einen S3-Lesezugriff.
- Auch Client-Verbindungen sind begrenzt: Request-Header müssen innerhalb von 10 s eintreffen, die vollständige
  Anfrage innerhalb von 15 s. Antworten müssen innerhalb von `--render-timeout` + 15 s geschrieben sein, und inaktive
  Keep-Alive-Verbindungen werden nach 120 s geschlossen. Request-Header sind auf 64 KiB begrenzt.

## Sicherheit {#security}

- **Die Endpunkte sind nicht authentifiziert.** Wer den Server erreicht, kann Pipelines für jedes Projekt anfragen,
  das das Token als Maintainer verwalten kann, und die Antwort enthält die CI-Konfiguration und den Plan des Projekts.
  Begrenze die Erreichbarkeit, wo möglich:
  - Selbst verwaltetes GitLab: Erlaube nur der GitLab-Instanz (den Rails- / Sidekiq-Hosts) auf Netzwerkebene den
    Zugriff auf den Server.
  - gitlab.com: Der Server muss öffentlich sein; behandle gerenderte Pipelines als nicht geheim.
- Werte geheimer CI/CD-Variablen sind nicht in gerenderten Pipelines enthalten. Die Plattform-API lässt sie weg.
- Betreibe den Server hinter einem TLS-terminierenden Reverse Proxy.

## Mehrere Replikas betreiben {#running-multiple-replicas}

Replikas können sich einen Bucket teilen. Der Schutz vor doppeltem Rendern gilt pro Prozess: Zwei Replikas, die
gleichzeitig die erste Anfrage für dasselbe Projekt bekommen, rendern es beide (die Ergebnisse sind identisch, der
letzte Schreibvorgang gewinnt). Nutze Sticky Routing nach Projekt-ID oder nimm gelegentliches doppeltes Rendern in
Kauf.

## Fehlerbehebung {#troubleshooting}

| Symptom | Ursache / Lösung |
| --- | --- |
| GitLab: `Included file ... does not have YAML extension!` | Die URL hat einen Query-String oder endet nicht auf `.yml`. Verwende die Bootstrap-Datei unverändert. |
| GitLab: `Remote file could not be fetched` / Timeout | Server von GitLab aus nicht erreichbar, oder das Rendern dauerte länger als GitLabs 30-s-Limit. Prüfe, dass `--render-timeout` unter 30 s liegt, und starte erneut, sobald der Cache warm ist. |
| Job `cid-pipeline-error` schlägt fehl | Der Server konnte die Pipeline nicht liefern, das Job-Log nennt den Grund. Bei Timeouts die Pipeline erneut starten, sobald das Rendern fertig ist. Ein fehlgeschlagenes Rendern wird ohne neuen Versuch gemeldet, bis `--render-failure-ttl` abgelaufen ist (die Meldung sagt, wann); die Ursache steht im Server-Log (`Failed to render pipeline`). |
| `404 repository with ID ... not found` (auch von `cid-pipeline-error` angezeigt) | Dem Token-Benutzer fehlt Maintainer-Zugriff, oder das Projekt ist archiviert oder leer. Mit `--log-level=debug` ausführen, um den Grund zu sehen. |
| Server beendet sich mit `Storage is configured but not usable` | Falscher Endpunkt / falsche Zugangsdaten, fehlender Bucket, ein TLS-Konflikt (`CID_STORAGE_S3_USE_SSL`) oder ein nicht vertrauenswürdiges Zertifikat (`x509: certificate signed by unknown authority` → `SSL_CERT_FILE` oder `CID_STORAGE_S3_TLS_VERIFY=false`). |
| Server protokolliert `running without pipeline cache` | Nicht alle von `CID_STORAGE_S3_{ENDPOINT,ACCESS_KEY,SECRET_KEY}` sind gesetzt. |
| Job scheitert mit `plan environment variable is empty or not set` | Der Job stammt nicht aus einer vom Server gerenderten Pipeline, oder die Variable wurde von einer Projekt- / Gruppenvariablen namens `CID_PLAN_*` überschrieben. |
| Rendern scheitert mit `exceeds the limit of 65536 bytes` | Der komprimierte Plan eines Workflows ist größer als 64 KB (ein sehr großes Monorepo). |
| Jobs bleiben pending (`no runners that match all of the job's tags`) | Die Runner-Tags existieren auf deiner Instanz nicht. Setze `CID_RUNNER_TAGS` (leer für keine), siehe [Runner-Tags](#runner-tags). |
| Pipeline ändert sich nach einem Push nicht | Derzeit erwartet: Der Cache ist nach CID-Version und Branch indiziert, nicht nach Commit. Lösche das zwischengespeicherte Objekt. |

## Bekannte Einschränkungen {#known-limitations}

- Rendert immer den Default-Branch; `<ref>` und `<source>` werden nur protokolliert.
- Der Cache wird bei einem Push nicht invalidiert.
- Eine GitLab-Instanz pro Server-Prozess.
- Keine Authentifizierung.
