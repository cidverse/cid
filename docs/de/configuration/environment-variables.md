# Umgebungsvariablen

## Normalisierte CI-Variablen (`NCI_*`) {#normalized-ci-variables-nci_}

CID normalisiert die Variablen des CI-Systems (GitHub Actions, GitLab CI, lokales git, ...) zu einem einheitlichen
Satz `NCI_*`-Variablen, sodass Actions überall gleich funktionieren. Jede Action bekommt sie. Die vollständige Liste
steht auf der Seite [CI-Normalisierung](../concepts/normalizeci.md#variables).

## Action-Umgebung {#action-environment}

Eine Action sieht nur `NCI_*` plus die Variablen, die ihre Metadaten in `access.env` deklarieren; Container-Actions
bekommen denselben gefilterten Satz. Deklarationen können sein:

| Flag | Wirkung |
| --- | --- |
| `secret` | Wert wird in Logs [geschwärzt](../security/redaction.md); GitHub-Workflows lesen ihn aus `secrets.NAME` |
| `required` | als erforderlich dokumentiert (Actions prüfen ihre Konfiguration selbst) |
| `pattern` | der Name ist eine Regex (z. B. `KUBECONFIG_.*_BASE64`); wird nicht in GitHub-Workflows gerendert |
| `networkURL` | der Host des Werts zur Planzeit wird zur Netzwerk-Allowlist des Steps hinzugefügt |

Wie Werte in erzeugte Jobs gelangen:

- **GitHub**: immer `GITHUB_TOKEN`, dazu jede deklarierte Variable, die kein Pattern ist: Secrets als
  `${{ secrets.NAME }}`, andere als `${{ secrets.NAME || vars.NAME }}`. Eine Variable zu deklarieren genügt, um sie
  verfügbar zu machen.
- **GitLab**: Jobs erben alle CI/CD-Variablen von Projekt / Gruppe / Instanz; CID filtert sie zur Laufzeit pro Action.

Jede Action-Seite im [Katalog](../actions/index.md) listet ihre Variablen.

## Kodierte und verschlüsselte Werte {#encoded-and-encrypted-values}

Werte können als `ENC[base64:...]` oder `ENC[pgp:...]` abgelegt werden, siehe
[Secret-Verwaltung](../security/secret-management.md#encoded-and-encrypted-values).

## Projekteinstellungen {#project-settings}

Als CI/CD-Variablen setzen (oder lokal in `env:` der `cid.yml` / `.env`), um das Verhalten von CID für ein Projekt zu
ändern.

| Variable | Beschreibung |
| --- | --- |
| `CID_SIGSTORE_SIGN` | `false` schaltet die schlüssellose Sigstore-Signierung ab |
| `CID_SBOM_SUPPLIER` | Supplier-Organisation in der CID-SBOM |
| `CID_SITE_URL` | öffentliche Basis-URL statischer Sites, überschreibt `NCI_PROJECT_PAGES_URL` ([statische Sites](../actions/static-sites.md#base-url)) |
| `CID_PAGES_MODULE` | Modul, dessen Site auf Pages veröffentlicht wird, falls mehrere Module eine Site bauen |
| `CID_EGRESS_FILTER` | `off`, `audit`, `block`: Modus des [Egress-Filters](../security/egress-filter.md) für `cid plan execute` |
| `CID_PROXY_JVM` | JVM-Proxy-Optionen, an JVM-basierte Scanner übergeben (z. B. `SONAR_SCANNER_OPTS`) |
| `CID_TEMP_DIR` | temporäres Verzeichnis für Steps |
| `CID_CERT_MOUNT_DIR` | CA-Zertifikate hierhin kopieren, bevor sie in Container eingehängt werden (Workaround für Docker-in-Docker) |
| `CID_MIRROR_URL` | Installationsskript: CID-Releases von einem Mirror herunterladen |
| `CID_SECRET_PGP_PRIVATE_KEY`, `CID_SECRET_PGP_PRIVATE_KEY_PASSWORD` | Schlüssel für [`ENC[pgp:...]`-Werte](../security/secret-management.md#encrypting-with-openpgp) |

## Von CID gesetzt {#set-by-cid}

Setze diese nicht selbst.

| Variable | Beschreibung |
| --- | --- |
| `CID_WORKFLOW_TYPE` | Workflow-Typ, vom Generator beim Planen gesetzt (nur Regeln) |
| `CID_WORKFLOW` | Workflow-Name in erzeugten GitHub-Jobs |
| `CID_LOGLEVEL` | Log-Level erzeugter Jobs (GitHub: aus dem Input des manuellen Auslösers) |
| `CID_PLAN_<WORKFLOW>` | eingebetteter Plan in server-gerenderten GitLab-Pipelines |
| `CID_CONVENTION_BRANCHING`, `CID_CONVENTION_COMMIT` | Konventionen aus `cid.yml` |
| `CID_API_ADDR`, `CID_API_SOCKET`, `CID_API_SECRET` | für Container-Actions gesetzt: wie die CID-API erreichbar ist |
| `CID_EGRESS_FILTER_ACTIVE`, `CID_EGRESS_CA_BUNDLE`, `CID_EGRESS_JAVA_TRUSTSTORE` | in Steps gesetzt, die unter dem Egress-Filter laufen ([Inspection-CA](../security/egress-policy.md#inspection-ca)) |

## Generator-Einstellungen {#generator-settings}

Von `cid app-run` / `cid app-server` aus ihrer eigenen Umgebung gelesen; eine CI/CD-Variable des Projekts mit
demselben Namen überschreibt sie für dieses Projekt.

| Variable | Beschreibung |
| --- | --- |
| `CID_RUNNER_TAGS` | kommagetrennte Runner-Tags aller Jobs (GitLab), Standard `saas-linux-small-amd64`, leer = beliebiger Runner ([Runner-Tags](../app/server-gitlab.md#runner-tags)) |
| `CID_RUNNER_TAGS_<STAGE>` | Runner-Tags einer Stage, z. B. `CID_RUNNER_TAGS_DEPLOY` |
| `CID_AUTO_MERGE_AFTER` | den CID-MR nach dieser Wartezeit automatisch mergen (z. B. `24h`, `1d`), `0` schaltet ab |
| `CID_EGRESS_FILTER` | in GitLab-Pipelines gerenderter Modus des Egress-Filters: `block` (Standard), `audit` oder `off`; in der Umgebung von `app-run` ist er der Standardwert von `--egress-filter` |

Plattform-Zugangsdaten (`GITHUB_APP_ID`, `GITLAB_SERVER`, ...) stehen unter
[App: Plattform-Zugangsdaten](../app/index.md#platform-credentials). Commit-Autor von `app-run`: `VCSAPP_AUTHOR_NAME`,
`VCSAPP_AUTHOR_EMAIL`. Variablen nur für den Server (S3-Cache, Timeouts, öffentliche URL) stehen unter
[GitLab-Server-Modus](../app/server-gitlab.md#environment-variables).
