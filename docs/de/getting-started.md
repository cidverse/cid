# Erste Schritte

CID erzeugt und pflegt die CI-Pipelines deiner Repositorys. Es erkennt, was ein Repository enthält (Go, Java, .NET,
Python, Node, Rust, Helm, ...), rendert GitHub-Actions- / GitLab-CI-Pipelines dafür und hält sie über Pull / Merge
Requests aktuell. Du schreibst keine Pipeline-Dateien und führst `cid` meist nie selbst aus.

## Setup wählen {#choose-a-setup}

| Setup | Für | Einstieg |
| --- | --- | --- |
| Verwaltete App auf github.com | Repositorys auf github.com | [GitHub App installieren](#githubcom) |
| Verwaltete App auf gitlab.com | Projekte auf gitlab.com | [Benutzer `cidverse-app` hinzufügen](#gitlabcom) |
| Self-Hosted | GitHub Enterprise, selbst verwaltetes GitLab oder eigene Richtlinien (Mirrors, Runner) | [App selbst betreiben](#self-hosted) |

### github.com {#githubcom}

1. Installiere die GitHub App [CID workflow generator](https://github.com/apps/cid-workflow) für dein Konto oder deine
   Organisation, für alle oder nur ausgewählte Repositorys.
2. Warte auf den Pull Request von CID (Branch `ci/cid-workflow-<cid-version>`), prüfe ihn und merge ihn.

Zum Beenden deinstallierst du die App oder entfernst das Repository aus ihrer Auswahl; die erzeugten Dateien bleiben,
bis du sie löschst.

### gitlab.com {#gitlabcom}

GitLab hat keine installierbaren Apps, daher arbeitet die verwaltete App über einen Bot-Benutzer:

1. Füge [`cidverse-app`](https://gitlab.com/cidverse-app) als Mitglied mit der Rolle **Maintainer** hinzu: in einem
   einzelnen Projekt (**Manage → Members → Invite members**) oder in einer Gruppe, was alle Projekte darin abdeckt.
2. Warte auf den Merge Request von CID (Branch `ci/cid-workflow-<cid-version>`), prüfe ihn und merge ihn.

Developer-Zugriff reicht nicht: CID liest die CI/CD-Variablen des Projekts (sie entscheiden, welche Actions geplant
werden), was GitLab nur Maintainern erlaubt, und listet nur Projekte auf, in denen es Maintainer ist.

Zum Beenden entfernst du das Mitglied; die erzeugten Dateien bleiben, bis du sie löschst.

### Self-Hosted {#self-hosted}

Du betreibst `cid app-run` (committet Pipelines über Merge Requests, GitHub und GitLab) oder `cid app-server` (liefert
GitLab-Pipelines bei Bedarf aus, nichts wird committet) mit deiner eigenen GitHub App oder deinem eigenen Bot-Benutzer.
Siehe [Workflow-Generator (App)](app/index.md) und [GitLab-Server-Modus](app/server-gitlab.md).

Mit `cid app-server` committet ein Projekt nur eine kleine Bootstrap-`.gitlab-ci.yml` und bekommt keine Merge
Requests, siehe [GitLab CI: Server-Modus](app/gitlab.md#server-mode). Alles andere auf dieser Seite gilt unverändert.

## Der Pull / Merge Request von CID {#the-cid-pull--merge-request}

CID erkennt die [Module](concepts/repoanalyzer.md) des Repositorys, plant den [Main-Workflow](workflows/main.md)
dafür und committet das Ergebnis:

| Plattform | Dateien |
| --- | --- |
| GitHub | `.github/workflows/cid-*.yml` (eine pro Workflow), `.cid/state-github.json`, `.cid/scripts/install.sh` |
| GitLab | `.gitlab-ci.yml`, `.cid/state-gitlab.json`, `.cid/scripts/install.sh` |

Prüfe ihn wie jede andere Änderung: Die State-Datei listet jeden Step mit seinen Tools, Umgebungsvariablen,
Netzwerkzugriffen und Berechtigungen. Spätere CID-Versionen und Repository-Änderungen, die die Pipeline betreffen,
kommen auf dieselbe Weise, als neuer oder aktualisierter Pull / Merge Request. Merge ihn oder lass ihn von CID nach
einer Wartezeit [automatisch mergen](#generator-settings).

Bearbeite die erzeugten Dateien nicht: Das nächste Rendern überschreibt sie.

## Was standardmäßig läuft {#what-runs-by-default}

| Pipeline | Auslöser | Was läuft |
| --- | --- | --- |
| Main | Push auf den Default-Branch | Build, Test, Lint, Scan; Paket-Veröffentlichung (Snapshots), falls ein Repository konfiguriert ist |
| Pull Request | Pull / Merge Request | Build, Test, Lint, Scan |
| Release | Tag `v1.2.3` | Build, Test, Scan, SBOMs, Checksummen, Signierung, Changelog, Release, Paket-Veröffentlichung, Pages, Deployments |
| Nightly | wöchentlicher Zeitplan | Build, Test, Lint, Scan |

Welche Actions laufen, hängt von den erkannten Build-Systemen ab; siehe den [Action-Katalog](actions/index.md) und den
vollständigen [Zeitplan](workflows/main.md#what-runs-when). `cid plan generate` zeigt den Plan lokal an, siehe
[CID lokal ausführen](cli/local.md).

## Dein Projekt konfigurieren {#configuring-your-project}

Alles wird über Dateien im Repository oder über CI/CD-Variablen konfiguriert, nie durch Bearbeiten der erzeugten
Dateien.

### Steuern, was erkannt wird {#controlling-what-is-detected}

- **Verzeichnisse ausschließen**: Trage sie in `.cidignore` ein (gleiche Syntax wie `.gitignore`).
  `testdata`-Verzeichnisse werden immer ignoriert. Siehe [Modulerkennung](concepts/repoanalyzer.md#scanning).
- **Mehrere Module**: Jede Build-Datei wird ein eigenes Modul mit eigenen Steps. Verschachtelte Gradle- / Maven-Projekte
  sind Submodule ihres Root-Projekts.

### Optionale Actions aktivieren {#enabling-optional-actions}

Die meisten optionalen Actions werden durch Setzen einer CI/CD-Variablen eingeschaltet. Regeln werden beim Rendern der
Pipeline ausgewertet, eine neue Variable wirkt also erst mit dem **nächsten Rendern** (nächster App-Lauf oder nächste
Cache-Aktualisierung im Server-Modus).

| Ziel | Variablen | Doku |
| --- | --- | --- |
| SonarQube- / SonarCloud-Analyse | `SONAR_TOKEN` (+ `SONAR_ORGANIZATION`, `SONAR_PROJECTKEY`, `SONAR_HOST_URL`) | [sonarqube-scan](actions/scanning.md#sonarqube-scan) |
| Maven- / Gradle-Pakete veröffentlichen | `MAVEN_REPO_URL` (oder `MAVEN_REPO_RELEASE_URL` / `MAVEN_REPO_SNAPSHOT_URL`) + Zugangsdaten | [Java](actions/java.md#gradle-publish) |
| Helm-Charts veröffentlichen | `HELM_OCI_REPOSITORY` oder `HELM_NEXUS_URL` | [Helm](actions/helm.md) |
| GPG statt schlüsselloser Signierung | `GPG_PRIVATE_KEY`, `GPG_PASSPHRASE` | [Signierung](supply-chain/signing.md#choosing-a-signing-method) |
| Schlüssellose Sigstore-Signierung abschalten | `CID_SIGSTORE_SIGN=false` | [Signierung](supply-chain/signing.md#sigstore-keyless) |
| SBOM-Supplier | `CID_SBOM_SUPPLIER` | [CID-SBOM](supply-chain/sbom.md) |
| Pages-Site-URL / -Modul | `CID_SITE_URL`, `CID_PAGES_MODULE` | [Statische Sites](actions/static-sites.md#variables) |

Jede Action-Seite listet die Variablen, die die Action liest. Eine Action sieht nur `NCI_*` und die Variablen, die sie
deklariert, siehe [Umgebungsvariablen](configuration/environment-variables.md#action-environment).

### Secrets {#secrets}

- **GitHub**: Speichere Secrets als Repository- / Organisations-**Secrets**, andere Einstellungen als Secrets oder
  **Variables**. Der erzeugte Job übergibt jede Variable, die eine Action deklariert (`secrets.NAME` oder
  `secrets.NAME || vars.NAME`).
- **GitLab**: Speichere sie als CI/CD-Variablen des Projekts / der Gruppe (masked, protected nach Bedarf). Jobs erben
  sie, CID filtert sie pro Action.
- Werte können auch verschlüsselt (`ENC[pgp:...]`) in Variablen, `cid.yml` oder Deployment-Dateien abgelegt werden,
  siehe [Secret-Verwaltung](security/secret-management.md).

Regeln sehen nur, ob ein Secret gesetzt ist, nie seinen Wert.

### Releases {#releases}

Pushe einen Tag `v<major>.<minor>.<patch>`. Die Release-Pipeline baut, signiert und veröffentlicht die Release-Assets
jedes Moduls (Binaries, SBOMs, Attestation, Checksummen, Changelog) in einem GitHub- / GitLab-Release. Details:
[Release-Actions](actions/release.md), [Supply Chain](supply-chain/index.md).

Signieren braucht auf github.com und gitlab.com keine Einrichtung (schlüsselloses Sigstore). Statische Sites brauchen
zusätzlich eine einmalige [GitHub-Pages-Einrichtung](actions/static-sites.md#github-pages-publish).

### Deployments {#deployments}

Die Stage `deploy` läuft in Release-Pipelines. Deployment-Steps werden einmal pro Deployment-**Environment** des
Repositorys (GitHub- / GitLab-Environments) geplant, dessen Name auf `release-.*` passt und dessen Variablen das
Deployment konfigurieren (siehe [Regeln: Environments](concepts/rules.md#environments)). Secrets, Schutzregeln und
Freigaben der Environments gelten wie gewohnt.

- Helm: Deployment-Module aus `.env-<environment>`-Dateien oder einer helmfile, siehe
  [Helm](actions/helm.md#deployment-modules).
- Ansible: siehe [Ansible](actions/ansible.md).

### Generator-Einstellungen {#generator-settings}

Die App liest einige Einstellungen aus CI/CD-Variablen des **Projekts**, die ihre Standardwerte überschreiben:

| Variable | Wirkung |
| --- | --- |
| `CID_RUNNER_TAGS`, `CID_RUNNER_TAGS_<STAGE>` | Runner-Tags der erzeugten GitLab-Jobs |
| `CID_EGRESS_FILTER` | `block` (Standard), `audit` oder `off`: [Egress-Filter](security/egress-filter.md) der GitLab-Jobs |
| `CID_AUTO_MERGE_AFTER` | den Merge Request von CID nach dieser Wartezeit automatisch mergen, `0` schaltet ab |

Siehe [Generator-Einstellungen](configuration/environment-variables.md#generator-settings).

### Netzwerkzugriff {#network-access}

Jeder Job darf nur die Hosts erreichen, die seine Actions deklarieren, plus die eigenen Hosts der Plattform (GitHub:
harden-runner, GitLab: Egress-Filter). Braucht ein Build einen weiteren Host (z. B. ein privates Paket-Repository),
kommt dieser meist aus der Build-Datei (Modul-Repositorys werden automatisch erlaubt) oder aus einer URL-Variablen, die
die Action deklariert (z. B. `MAVEN_REPO_URL`). Ansonsten frag den Betreiber der App: Die Allowlist wird beim Rendern der
Pipeline festgelegt und kann vom Projekt nicht erweitert werden.
Siehe [Sicherheit](security/index.md#network-allow-lists).

## Release-Kanäle {#release-channels}

Neue CID-Versionen kommen als neue Pull / Merge Requests. Standardmäßig bekommt ein Repository stabile Releases. Für
frühere Releases fügst du dem Repository ein Topic hinzu (GitHub: **About → Topics**, GitLab: **Settings → General →
Topics**):

| Topic | Kanal |
| --- | --- |
| – | `production`: stabile Releases (Standard) |
| `cid-wf-beta` | `beta`: Releases, bevor sie stabil werden |
| `cid-wf-alpha` | `alpha`: die neuesten Releases, nur für die eigenen Namespaces des CID-Projekts (andere Repositorys bleiben auf `production`) |

Entferne das Topic, um zu `production` zurückzukehren.

## Fehlerbehebung {#troubleshooting}

| Symptom | Prüfen |
| --- | --- |
| Eine Action läuft nicht | Ihre Regeln: Build-System, Workflow-Typ, benötigte Variable. Variablen zählen erst nach dem nächsten Rendern. `cid plan generate` [lokal](cli/local.md) zeigt den Plan ohne Workflow-Typ. |
| Ein Job erreicht einen Host nicht | Den Netzwerkzugriff des Steps in der State-Datei; `egress.json` in den Job-Artefakten (GitLab) listet abgelehnte Anfragen. |
| Ein Secret ist im Job leer | Die Action muss die Variable deklarieren; auf GitHub muss sie ein Secret oder eine Variable des Repositorys / der Organisation / des Environments sein. |
| GitLab-Job `cid-pipeline-error` | Der Server-Modus konnte die Pipeline nicht rendern, das Job-Log nennt den Grund, siehe [Fehlerbehebung](app/server-gitlab.md#troubleshooting). |

## Nächste Schritte {#next-steps}

- [Action-Katalog](actions/index.md): was für dein Build-System läuft und wie du es konfigurierst
- [Main-Workflow](workflows/main.md): Stages, Workflow-Typen und was wann läuft
- [Supply Chain](supply-chain/index.md): was ein Release enthält und wie du es verifizierst
- [CID lokal ausführen](cli/local.md): den Plan oder einen einzelnen Step auf deinem Rechner ausführen
