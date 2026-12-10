# App-Konfiguration (`--config`)

`cid app-run`, `cid app-server`, `cid plan generate` und `cid plan execute` akzeptieren `--config <file>`, eine
YAML-Datei, die kontrolliert, wer cid betreibt. Anders als die `cid.yml` oder die CI/CD-Variablen eines Projekts können
Projekte sie nicht überschreiben, und es gibt keine Umgebungsvariablen dafür. Unbekannte Keys und ungültige Werte
führen beim Start zu einem Fehler.

```bash
cid app-run -c all --config /etc/cid/config.yaml
cid app-server --config /etc/cid/config.yaml
cid plan generate --config cid-config.yaml
cid plan execute --step <slug> --config cid-config.yaml
```

`plan execute` verwendet die Datei nur, wenn es den Plan selbst erzeugt (kein `--state-file` / `--state-wf-name` /
`--plan-env`). Ein gespeicherter Plan enthält bereits die Einstellungen, mit denen er gerendert wurde, erzeugte
Pipelines brauchen zur Laufzeit also keine Konfigurationsdatei.

## Registry-Mirrors {#registry-mirrors}

```yaml
mirrors:
  maven:                { url: https://nexus.corp/repository/maven-public/ }
  gradle-plugins:       { url: https://nexus.corp/repository/gradle-plugins/ }
  gradle-distributions: { url: https://nexus.corp/repository/gradle-distributions/ }
  npm:
    url: https://nexus.corp/repository/npm/
    credentials: { username: NEXUS_USER, password: NEXUS_TOKEN } # names of CI variables, never values
  pypi:                 { url: https://nexus.corp/repository/pypi/simple/ }
  go:                   { url: https://nexus.corp/repository/go/ }
  go-sumdb:             { url: https://nexus.corp/repository/gosum/ }
  cargo:                { url: https://nexus.corp/repository/cargo/ }
  nuget:                { url: https://nexus.corp/repository/nuget/v3/index.json }
  trivy-db:             { url: https://registry.corp:5000/aquasecurity }
  cid:                  { url: https://nexus.corp/repository/cid-releases/ }
```

Jeder Typ ist optional. Validierung:

- der Typ muss einer der unten aufgeführten sein;
- `url` muss eine absolute `http`- / `https`-URL ohne Zugangsdaten, Query oder Fragment sein;
- `credentials.password` ist erforderlich, wenn `credentials` gesetzt ist, und beide Felder müssen Variablennamen sein
  (`[A-Za-z_][A-Za-z0-9_]*`).

Ein Mirror **ersetzt** seine Upstream-Registry:

- **Planzeit**:
  - Netzwerkeinträge der Action für die Upstream-Registry werden entfernt, und host:port des Mirrors wird hinzugefügt.
  - Der Mirror behält die Zugriffsstufe der Einträge, die er ersetzt. Zum Beispiel ergibt eine nur lesbare Registry
    einen nur lesbaren Mirror (gleiche HTTP-Methoden, beliebiger Pfad).
  - Modul-Repositorys mit denselben Hosts (z. B. der Go-Proxy, Maven Central) werden ebenfalls entfernt.
  - Die Allowlists von harden-runner / Egress-Filter enthalten die Upstream-Registry daher nicht mehr.
  - Die Mirrors, die ein Step nutzt, werden im Plan gespeichert. Steps, die keine gespiegelte Registry nutzen, bleiben
    unverändert.
- **Laufzeit**: CID konfiguriert die Tools des Steps über Umgebungsvariablen, und die Actions für maven / gradle / cargo
  / dotnet fügen erzeugte Konfigurationsdateien hinzu (siehe Tabelle).
  - Erzeugte Dateien werden in das temporäre Verzeichnis des Steps geschrieben und heißen `cid-mirror.*`.
  - Die Mirror-Umgebung überschreibt Projektvariablen mit demselben Namen, z. B. eine CI-Variable `GOPROXY`.

| Typ | Mirror (Repository-Art) | Ersetzte Upstream-Hosts | Tool-Konfiguration |
| --- | --- | --- | --- |
| `maven` | Maven-2-Repository (Proxy / Gruppe) | repo.maven.apache.org, repo1.maven.org | Maven: `--global-settings` mit einem Mirror `mirrorOf *`, Wrapper über `MVNW_REPOURL`. Gradle: Init-Skript, das jedes Remote-Maven-Repository auf den Mirror umleitet. Siehe unten. |
| `gradle-plugins` | Maven-2-Proxy von `https://plugins.gradle.org/m2/` | plugins.gradle.org, plugins-artifacts.gradle.org | Gradle-Init-Skript: Plugin-Portal-Repositorys, inkl. des impliziten |
| `gradle-distributions` | Raw-Proxy von `https://services.gradle.org/distributions/` | services.gradle.org, downloads.gradle.org | Wrapper-Kopie, deren `distributionUrl` auf den Mirror zeigt. Siehe unten. |
| `npm` | npm-Registry | registry.npmjs.org, registry.yarnpkg.com | `NPM_CONFIG_REGISTRY`, `YARN_REGISTRY` (yarn 1), `YARN_NPM_REGISTRY_SERVER` (yarn berry) |
| `pypi` | PyPI-Proxy, URL der Simple API | pypi.org, files.pythonhosted.org | `PIP_INDEX_URL`, `UV_DEFAULT_INDEX` |
| `go` | Go-Modul-Proxy | proxy.golang.org, storage.googleapis.com | `GOPROXY` (ohne `direct`-Fallback) |
| `go-sumdb` | Proxy von `https://sum.golang.org` | sum.golang.org | `GOSUMDB=sum.golang.org <url>`; Checksummen werden weiterhin gegen den Schlüssel von sum.golang.org geprüft |
| `cargo` | Proxy einer Cargo-Sparse-Registry | crates.io, index.crates.io, static.crates.io | `cargo --config <file>`: `source.crates-io.replace-with` eine Sparse-Registry `cid-mirror` |
| `nuget` | NuGet-v3-Feed, URL der `index.json` | api.nuget.org | `dotnet restore --configfile <file>`: der Mirror ist die einzige Paketquelle |
| `trivy-db` | OCI-Registry-Präfix, das `trivy-db`, `trivy-java-db`, `trivy-checks` enthält | mirror.gcr.io | `TRIVY_DB_REPOSITORY`, `TRIVY_JAVA_DB_REPOSITORY`, `TRIVY_CHECKS_BUNDLE_REPOSITORY` (`<url host/path>/trivy-db` usw.) |
| `cid` | Raw-Proxy von `https://github.com/cidverse/cid/releases/download/` | objects.githubusercontent.com, release-assets.githubusercontent.com (Allow-Liste des Workflows) | Download-Basis des erzeugten Installationsskripts (`.cid/scripts/install.sh`, bei `app-server` inline). Siehe unten. |
| `cid-oci` | OCI-Registry-Präfix mit den OCI-Artefakten von CID (derzeit die Container-Images) (z. B. `https://registry.example.com/cidverse`) | ghcr.io, pkg-containers.githubusercontent.com (Allow-Liste des Workflows) | das Präfix `ghcr.io/cidverse` der Container-Executables des Katalogs wird zur Laufzeit ersetzt. Siehe unten. |

Hinweise:

- **maven**: Jedes Remote-Repository wird umgeleitet, nicht nur Maven Central, der Mirror muss also alle bedienen
  (z. B. ein Gruppen-Repository). Benutzereinstellungen wie Deploy-Zugangsdaten gelten weiterhin;
  Veröffentlichungs-Repositorys werden nicht geändert.
- **gradle-distributions**: Projekte, deren `distributionUrl` nicht auf gradle.org liegt, behalten sie. Der Wrapper
  prüft weiterhin `distributionSha256Sum`; die Wrapper-Prüfung nutzt die mit CID gebündelten Checksummen, dann die
  `.sha256`-Dateien des Mirrors.
- **cid**: wird nur von `cid app-run` / `cid app-server` genutzt und in das Installationsskript der erzeugten
  Pipelines gerendert. Der Mirror liefert das Layout der GitHub-Releases: `<url>/v<version>/linux_amd64` und `.asc`.
  Checksumme und GPG-Signatur werden weiterhin geprüft, dem Mirror muss also nicht vertraut werden. github.com bleibt
  in der Allow-Liste (Host der GitHub-Plattform), nur die Hosts der Release-Downloads werden ersetzt.
- **cid-oci**: Die Container-Executables des Katalogs (`ghcr.io/cidverse/<name>`) werden von
  `<url host/path>/<name>` mit demselben Digest gezogen, der Mirror muss die Images also unverändert ausliefern. Ohne
  Mirror ziehen Jobs auf gitlab.com (`CI_SERVER_HOST`) aus `registry.gitlab.com/cidverse/container-images`, um auf der
  Plattform zu bleiben; alle anderen Jobs nutzen ghcr.io. Ein konfigurierter Mirror ist die einzige Quelle. Images werden
  anonym gezogen, Zugangsdaten werden nicht unterstützt. ghcr.io fällt aus der Allow-Liste des Workflows, Steps, die
  andere ghcr.io-Images ziehen, müssen den Host also selbst deklarieren.

### Zugangsdaten {#credentials}

`credentials.username` / `credentials.password` benennen CI-Variablen. Ihre Werte werden zur Laufzeit aus der
Job-Umgebung gelesen und gelangen nie in den Plan oder die erzeugten Workflows. Die Variablen werden der Umgebung des
Steps als Secrets hinzugefügt (GitHub-Jobs bekommen `${{ secrets.NAME }}`, GitLab-Jobs erben ihre Variablen) und in den
Logs [geschwärzt](../security/redaction.md). Ist eine Variable nicht gesetzt, wird der Mirror ohne Authentifizierung
verwendet und eine Warnung protokolliert.

| Typ | Mit Benutzername | Ohne Benutzername (Token) |
| --- | --- | --- |
| `maven` | Maven: Server-Zugangsdaten `${env.NAME}`; Maven-Wrapper: `MVNW_USERNAME` / `MVNW_PASSWORD` (Benutzername `token`, wenn keiner gesetzt ist). Gradle: `PasswordCredentials` aus `System.getenv` | `Authorization: Bearer <token>` |
| `gradle-plugins` | wie `maven` (Gradle) | wie `maven` (Gradle) |
| `gradle-distributions` | Wrapper-System-Properties `gradle.wrapperUser` / `gradle.wrapperPassword`, geschrieben in eine `gradle.properties` (Modus 0600) im temporären Verzeichnis des Steps: Der Wrapper liest Zugangsdaten nur aus System-Properties. Die Checksummen-Abfrage von CID nutzt dieselben Werte. | Benutzername `token` |
| `npm` | `_auth` in einer erzeugten `NPM_CONFIG_USERCONFIG` (der Wert stammt aus `CID_MIRROR_NPM_AUTH`, die Datei enthält also kein Secret), `YARN_NPM_AUTH_IDENT` | `_authToken`, `YARN_NPM_AUTH_TOKEN` |
| `pypi`, `go`, `go-sumdb` | in der URL (`https://user:password@...`) | Benutzername `token` |
| `cargo` | `CARGO_REGISTRIES_CID_MIRROR_TOKEN=Basic <base64>` | das Token unverändert |
| `nuget` | `%NAME%` in der erzeugten Konfiguration | Benutzername `cid` (NuGet verlangt einen) |
| `trivy-db` | `TRIVY_USERNAME` / `TRIVY_PASSWORD` | nur `TRIVY_PASSWORD` |
| `cid` | `curl`-Basic-Auth aus einer temporären Konfigurationsdatei (Modus 0600), nicht auf der Kommandozeile. GitHub übergibt die Variablen an den Step `Prepare Tooling`. | Benutzername `token` |
| `cid-oci` | nicht unterstützt | nicht unterstützt |

### Container-Actions {#container-actions}

Container-Actions bekommen die Mirror-Umgebung (`GOPROXY`, `NPM_CONFIG_REGISTRY`, ...) im Container. Sie sehen die
Mirrors des Steps außerdem im Feld `mirrors` der Action-Konfiguration (`GET /v1/job/config`, `ActionConfig` in
`pkg/core/restapi/openapi.yaml`). Zugangsdaten stehen dort nur als Variablennamen.

### Einschränkungen {#limitations}

- **Poetry** kann seine Paketquellen nur in `pyproject.toml` ändern, Poetry-Steps nutzen daher weiterhin pypi.org
  (ihre PyPI-Hosts sind nicht getaggt).
- **Lockfiles mit absoluten URLs**: npm schreibt `registry.npmjs.org`-URLs aus `package-lock.json` auf die
  konfigurierte Registry um. Lockfiles von Yarn 1 und uv behalten ihre gespeicherten URLs.
- **Gradle**: Konfiguriere `maven` und `gradle-plugins` zusammen. Das Plugin-Portal leitet einige Downloads auf Maven
  Central um, das blockiert ist, sobald `maven` gespiegelt wird.
- **NuGet**: `--configfile` ersetzt die `nuget.config` des Projekts, zusätzliche Quellen darin werden also ignoriert.
- **Noch nicht gespiegelt**: Helm- / OCI-Registries, Ansible Galaxy, Container-Images außerhalb des CID-Katalogs und die
  GPG-Schlüsselabfrage des Installationsskripts (keyserver.ubuntu.com).

### Caching (`app-server`) {#caching-app-server}

Der Fingerprint der Einstellungen ist Teil des Pipeline-Cache-Keys (`<cid-version>+<fingerprint>/...`), eine Änderung
der Konfigurationsdatei liefert also keine Pipelines aus, die mit den alten Mirrors gerendert wurden.
