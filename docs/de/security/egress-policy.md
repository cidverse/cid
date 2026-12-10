# Egress-Policy

Der [Egress-Filter](egress-filter.md) und harden-runner setzen dieselben Allowlists durch. Einträge haben die Form der
Netzwerkzugriffe einer Action (`access.network`: `host`, `type`, `httpRules`, `allowedIPs`). Plan und State-Datei
speichern jeden Eintrag als String in [Kurzform](#short-form), `--egress-allow` nimmt die Kurzform, und
[Policy-Dateien](#policy-file) nutzen YAML. Alle unterstützen jedes Feld.

Erzeugte GitHub-Workflows übergeben harden-runner nur den Host-Teil (`allowed-endpoints`); Typen, HTTP-Regeln und
erlaubte IPs setzt nur der CID-Egress-Filter durch.

## Hosts {#hosts}

| Eintrag | Bedeutung |
| --- | --- |
| `github.com:443` | Host auf einem Port |
| `github.com` / `github.com:*` | Host auf beliebigem Port |
| `*.githubusercontent.com:443` | Subdomains (nicht die Domain selbst) |
| `140.82.112.3:443`, `[2001:db8::1]:443` | IP-Adresse |
| `10.0.0.0/8`, `[2001:db8::/32]:443` | CIDR |

## Eintragstypen {#entry-types}

| Typ | Verhalten |
| --- | --- |
| leer (Standard) | Verbindungsprüfung: TLS-SNI / HTTP-`Host` muss zum Host passen, die Verbindung wird ohne Entschlüsselung weitergeleitet |
| `tcp` | rohe Weiterleitung, keine Protokollerkennung |
| `http` | Prüfung der Anfragen: TLS wird mit der [Inspection-CA](#inspection-ca) terminiert, und jede Anfrage wird gegen die [HTTP-Regeln](#http-rules) geprüft |

`allowed-ips` listet Adressen / CIDRs, auf die der Host auflösen darf. Das ist für Hosts nötig, die auf private
Adressen auflösen, die sonst blockiert werden (siehe [Adressschutz](egress-internals.md#how-it-works)).

## Kurzform {#short-form}

Verwendet im Plan, in der State-Datei und in `--egress-allow`:

```
[<type>://]<host>[|<rule>]...[|ips=<prefix>,...]
```

Einfache Einträge sind nur der Host.

| Eintrag | Bedeutung |
| --- | --- |
| `api.nuget.org:443` | Verbindungsprüfung, weitergeleitet |
| `tcp://db.example:5432` | `type: tcp` |
| `http://registry.npmjs.org:443` | `type: http` ohne Regeln (prüfen, jede Anfrage erlauben) |
| `http://api.github.com:443\|GET,HEAD:/repos/cidverse/**\|/repos/cidverse/cid/issues/**` | `type: http` mit zwei Regeln |
| `http://crl3.digicert.com:80\|GET,HEAD:/*.crl` | unverschlüsseltes HTTP, ohne Inspection-CA geprüft |
| `gitlab.internal.example:443\|ips=10.20.0.0/16` | `allowed-ips` |

Eine Regel ist `<methods>:<paths>`, `<paths>` (beliebige Methode, beginnt mit `/`) oder `<methods>` (beliebiger Pfad).
Methoden und Pfade sind kommagetrennt, Pfade dürfen also kein `,`, `|` oder Leerzeichen enthalten. Regeln implizieren
`type: http`.

## Policy-Datei {#policy-file}

`cid plan execute --egress-policy-file <file>`:

```yaml
network:
  # tls sni / http host verified, relayed without decryption
  - host: proxy.golang.org:443
  - host: "*.githubusercontent.com:443"

  # read-only access to the npm registry (blocks publishing)
  - host: registry.npmjs.org:443
    type: http
    http:
      rules:
        - methods: [GET, HEAD, OPTIONS]

  # GitHub API: read one organization, write only issues of one repository
  - host: api.github.com:443
    type: http
    http:
      rules:
        - methods: [GET, HEAD]
          paths: ["/repos/cidverse/**"]
        - paths: ["/repos/cidverse/cid/issues/**"]

  # raw tcp, no protocol detection
  - host: db.example:5432
    type: tcp

  # internal host that resolves to a private address
  - host: gitlab.internal.example:443
    allowed-ips: [10.20.0.0/16]

  # static network
  - host: 10.0.0.0/8
```

| Feld | Beschreibung |
| --- | --- |
| `host` | siehe [Hosts](#hosts) |
| `type` | leer, `tcp` oder `http`, siehe [Eintragstypen](#entry-types) |
| `http.rules` | erlaubte Anfragen als `{methods, paths}`; leere `methods` / `paths` passen auf alles |
| `allowed-ips` | Adressen / CIDRs, auf die der Host auflösen darf, öffnet auch private Bereiche |

## HTTP-Regeln {#http-rules}

Für Einträge vom `type: http`:

- **Standardmäßig verweigert**: Eine Anfrage ist erlaubt, wenn mindestens eine Regel auf sie passt; ein Eintrag ohne
  Regeln erlaubt jede Anfrage. Ob eine abgelehnte Anfrage blockiert (`403`) oder nur gemeldet wird, folgt dem Modus des
  Filters.
- **Methoden** sind HTTP-Methoden oder `*`.
- **Pfade**: `*` passt innerhalb eines Segments, `**` (ganzes Segment) passt auf ein oder mehrere Segmente.
  `/repos/org/repo/**` deckt alles unterhalb des Repositorys ab, nicht `/repos/org/repo` selbst.
- Pfade werden **dekodiert** verglichen (`%2F` ist ein `/`, z. B. npm-Scoped-Packages `/@types%2Fnode`). Anfragen mit
  `.`- / `..`-Segmenten (auch kodiert) oder mit einem `Host` / `:authority`, der nicht zur Verbindung passt, werden
  immer abgelehnt.
- **Überlappende Einträge**: Mehrere Einträge können auf eine Verbindung passen. Ist einer davon vom `type: http`,
  werden Anfragen geprüft, und die anderen Einträge erlauben keine zusätzlichen Anfragen. Ein `http`-Eintrag schränkt
  den Host daher für den ganzen Job ein.

HTTP/1.1 (inklusive Keep-Alive und WebSocket-Upgrades) und HTTP/2 (ALPN `h2`, gemultiplexte Streams, gRPC-Trailer)
werden unterstützt, unabhängig voneinander auf Client- und Serverseite.

## Inspection-CA {#inspection-ca}

Wird nur angelegt, wenn ein Eintrag vom `type: http` auf einem anderen Port als 80 existiert (unverschlüsseltes HTTP
wird ohne sie geprüft). Die CA ist ECDSA P-256, 24 Stunden gültig und wird nur im Speicher gehalten;
Leaf-Zertifikate werden pro Hostname ausgestellt. Upstream-Zertifikate werden gegen die System-Roots geprüft, die vor
dem Hinzufügen der CA geladen wurden. Clients, die der CA nicht vertrauen, scheitern beim Handshake; sie werden nie
stillschweigend auf eine ungeprüfte Verbindung herabgestuft.

Wie Tools ihr vertrauen:

| Wo | Wie |
| --- | --- |
| System-Trust-Bundles | die CA wird an `/etc/pki/ca-trust/...`, `/etc/ssl/certs/ca-certificates.crt` und `/etc/ssl/cert.pem` angehängt und beim Herunterfahren wiederhergestellt |
| Eigenständiges Bundle | `$CID_EGRESS_CA_BUNDLE`: die Roots der Umgebung, in der CID läuft (`$SSL_CERT_FILE` oder das System-Bundle, plus jedes Zertifikat in `$SSL_CERT_DIR`, damit interne Root-CAs vertrauenswürdig bleiben), und die Inspection-CA; wird beim Herunterfahren entfernt |
| Lokale Befehle | `SSL_CERT_FILE` zeigt auf das eigenständige Bundle, dazu `NODE_EXTRA_CA_CERTS` / `REQUESTS_CA_BUNDLE`, sofern nicht bereits gesetzt (node, python requests / pip und rustls-basierte Tools wie uv ignorieren die System-Bundles) |
| Container | das Bundle wird unter `/cid/certs/egress-ca-bundle.crt` eingehängt, und `SSL_CERT_FILE`, `NODE_EXTRA_CA_CERTS`, `REQUESTS_CA_BUNDLE`, `PIP_CERT`, `CURL_CA_BUNDLE`, `GIT_SSL_CAINFO` und `CARGO_HTTP_CAINFO` zeigen darauf; es läuft wie die anderen Zertifikat-Mounts über `CID_CERT_MOUNT_DIR` (Docker-in-Docker) |
| Java | ein JKS-Truststore mit den Zertifikaten des Bundles (`$CID_EGRESS_JAVA_TRUSTSTORE`, Passwort `changeit`); lokale Befehle bekommen `-Djavax.net.ssl.trustStore=... -Djavax.net.ssl.trustStoreType=JKS -Djavax.net.ssl.trustStorePassword=changeit` an `JAVA_TOOL_OPTIONS` angehängt, Container bekommen ihn unter `/cid/certs/egress-truststore.jks` eingehängt und `JAVA_TOOL_OPTIONS` gesetzt (ersetzt einen Standard des Images) |

Jede JVM, auch abgespaltene Gradle- / Maven-Daemons, übernimmt `JAVA_TOOL_OPTIONS` und gibt
`Picked up JAVA_TOOL_OPTIONS: ...` auf stderr aus. Ein vom Build selbst gesetzter `javax.net.ssl.trustStore` (z. B. in
`gradle.properties`) hat Vorrang und vertraut der Inspection-CA nicht.
