# Selbst betriebener Workflow-Generator (App)

Dieser Abschnitt richtet sich an Betreiber, die eine eigene Instanz der App betreiben, z. B. für GitHub Enterprise,
selbst verwaltetes GitLab oder mit eigenen Registry-Mirrors und Runnern. Auf github.com und gitlab.com kannst du
stattdessen die verwaltete App nutzen, siehe [Erste Schritte](../getting-started/index.md#choose-a-setup).

Die CID GitHub / GitLab App ist CID selbst. Sie rendert die CI-Konfiguration vieler Repositorys aus dem
[Main-Workflow](../workflows/main.md) und hält sie über Pull / Merge Requests aktuell. Projekte bearbeiten die
erzeugten Dateien nie; Änderungen kommen aus neuen CID-Versionen, Action-Metadaten und CI/CD-Variablen.

| Modus | Befehl | Ergebnis |
| --- | --- | --- |
| Batch | `cid app-run` | committet die gerenderten Dateien auf einen Branch und öffnet / aktualisiert einen PR / MR pro Repository |
| Bei Bedarf (GitLab) | `cid app-server` | liefert die Pipeline über `include:remote` aus, nichts wird committet, siehe [GitLab-Server-Modus](server-gitlab.md) |
| Prüfen | `cid app-list` | listet die Repositorys, die die Zugangsdaten sehen können, mit Kanal |

| Seite | Inhalt |
| --- | --- |
| [App-Konfiguration](operator-config.md) | `--config`-Datei: Registry-Mirrors |
| [GitHub](github.md), [GitLab](gitlab.md) | wie die erzeugten Pipelines aussehen |
| [GitLab-Server-Modus](server-gitlab.md) | `cid app-server` betreiben |

Einstellungen aus der Umgebung (Runner-Tags, Auto-Merge, Egress-Filter) stehen unter
[Generator-Einstellungen](../configuration/environment-variables.md#generator-settings).

## Plattform-Zugangsdaten {#platform-credentials}

Werden aus der Umgebung gewählt, eine der folgenden:

| Plattform | Variablen |
| --- | --- |
| GitHub App | `GITHUB_APP_ID` + `GITHUB_APP_PRIVATE_KEY_FILE` (Pfad zum privaten Schlüssel der App) |
| GitHub-Benutzer | `GITHUB_USERNAME` + `GITHUB_TOKEN` |
| GitLab | `GITLAB_SERVER` + `GITLAB_ACCESS_TOKEN` |

## Erzeugte Dateien {#generated-files}

| Plattform | Dateien |
| --- | --- |
| GitHub | `.github/workflows/cid-<workflow>.yml` pro Workflow (`cid-main.yml`, `cid-release.yml`, `cid-pull-request.yml`, `cid-nightly.yml`), `.cid/state-github.json`, `.cid/scripts/install.sh` |
| GitLab | `.gitlab-ci.yml` (alle Workflows in einer Datei), `.cid/state-gitlab.json`, `.cid/scripts/install.sh` |

Die State-Datei enthält pro Workflow den beim Rendern erzeugten [Plan](../concepts/pipeline-model.md#plan) (Steps,
Zugriffe, Abhängigkeiten) und die globale Netzwerk-Allowlist. Jeder Job führt
`cid plan execute --state-file .cid/state-<provider>.json --state-wf-name <workflow> --step <slug>` aus, was ein Job tut,
ist also beim Rendern der Pipeline festgelegt und wird im MR geprüft.

`.cid/scripts/install.sh <version> <sha256> <gpg-fingerprint>` lädt das fixierte CID-Release herunter, prüft dessen
SHA-256 und GPG-Signatur und installiert es (GitHub: in den Tool-Cache des Runners).

## `cid app-run` {#cid-app-run}

```bash
cid app-run -c all                       # every repository
cid app-run -c production -e '^my-group/' # by channel and <namespace>/<name> regex
cid app-run -c all --config operator.yaml --egress-filter audit
```

Für jedes ausgewählte Repository:

1. In ein temporäres Verzeichnis klonen und den Branch `ci/cid-workflow-<cid-version>` anlegen.
2. Die CI/CD-Variablen und Deployment-Environments des Projekts laden; Module erkennen.
3. Einen Plan pro Workflow-Typ erzeugen und die Dateien rendern.
4. Bei Änderungen: optional den vorherigen MR [automatisch mergen](#auto-merge), sonst committen, force-pushen und den
   MR anlegen / aktualisieren (ID `cid-workflow-<hash>`, sodass erneute Läufe denselben MR aktualisieren).

Repositorys werden übersprungen, wenn ihr Kanal oder die `--expr`-Regex nicht passt. Der leere Standardkanal passt auf
nichts, übergib `-c all`, um jedes Repository zu verarbeiten.

### Kanäle {#channels}

Repositorys entscheiden sich über Topics für frühe Versionen:

| Kanal | Bedingung |
| --- | --- |
| `alpha` | Topic `cid-wf-alpha` in einem freigegebenen Namespace |
| `beta` | Topic `cid-wf-beta` |
| `production` | Standard |

### Auto-Merge {#auto-merge}

Mit `CID_AUTO_MERGE_AFTER` (z. B. `24h`, `1d`; `0` schaltet ab) in der Umgebung von `app-run` oder als Projektvariable
merged CID vor dem Pushen seinen eigenen offenen MR des Branches der aktuellen Version, wenn:

- der MR älter als die Wartezeit ist (seit Erstellung) und kein Entwurf ist,
- er mergebar ist,
- jede geänderte Datei einem frischen Rendern am Head-Commit des MR entspricht.

Ein Merge überspringt den Push. Die Reihenfolge ist wichtig: Jeder Push startet die MR-Pipeline neu, erst zu mergen
lässt MRs also altern.

## Workflow-Konfiguration {#workflow-configuration}

Die App rendert einen CI-Workflow pro [Workflow-Typ](../workflows/main.md#workflow-types) (main, release, pull
request, nightly).

Standardwerte: Job-Timeout 20 Minuten, Egress-Policy `block` (GitHub: harden-runner, GitLab: eingebauter
Egress-Filter), Container-Runtime `podman` (GitLab). Änderungen an diesen Dateien lösen keine Workflows aus:
`README.md`, `LICENSE`, `.gitignore`, `.gitattributes`, `.editorconfig`, `renovate.json`, `CODEOWNERS`, `SECURITY.md`
(GitHub `paths-ignore`).

Plattformspezifisches: [GitHub](github.md), [GitLab](gitlab.md).

## Rendern ist isoliert {#rendering-is-isolated}

Jedes Repository wird mit seiner eigenen Konfiguration gerendert. Die eigene Umgebung der App und `.env` werden
ignoriert, sodass parallele Renders sich nicht beeinflussen und Zugangsdaten der App nie in die Regeln eines Projekts
gelangen.
