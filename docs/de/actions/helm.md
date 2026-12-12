# Helm und Helmfile

Helm-Charts sind Module mit `MODULE_BUILD_SYSTEM == "helm"` (eine `Chart.yaml`). Deployments sind Module mit einem
Deployment-Typ (`MODULE_DEPLOYMENT_TYPE`) `helm` oder `helmfile`.

## Deployment-Module {#deployment-modules}

repoanalyzer erkennt Deployments an einer helmfile oder an **dotenv**-Deployment-Dateien (Deployment-Spec `dotenv`).
Bei dotenv-Deployments liest CID `.env-common` im Modulverzeichnis und die Deployment-Datei des Moduls. Deren
Eigenschaften (z. B. `DEPLOYMENT_CHART`, `DEPLOYMENT_NAMESPACE`) werden in die Action-Umgebung übernommen, wobei
CI/CD-Variablen Vorrang haben. Werte können Variablen referenzieren (Platzhalter werden gegen die Action-Umgebung
aufgelöst) und verschlüsselt sein (`ENC[...]`, siehe [Secret-Verwaltung](../security/secret-management.md)).

## helm-build {#helm-build}

| | |
| --- | --- |
| Stage | build |
| Tools | `helm` |
| Output | `helm-chart` / `tgz` |
| Run if changed | `**/*` im Chart-Verzeichnis (GitLab-Merge-Requests) |

Führt `helm dependency build` und `helm package` aus. Eine Chart-Version `0.0.0` wird durch den Branch- / Tag-Namen
(`NCI_COMMIT_REF_NAME`) ersetzt.

## helm-lint {#helm-lint}

| | |
| --- | --- |
| Stage | lint |
| Tools | `helm` |

Führt `helm dependency build` und `helm lint . --strict` aus.

## helm-publish-nexus {#helm-publish-nexus}

| | |
| --- | --- |
| Stage | publish (main und release) |
| Läuft, wenn | `HELM_NEXUS_URL` gesetzt ist |
| Input | `helm-chart` / `tgz` |

Lädt das gepackte Chart in ein Nexus-Helm-Repository hoch.

| Variable | Beschreibung |
| --- | --- |
| `HELM_NEXUS_URL` | URL des Nexus-Servers (erforderlich) |
| `HELM_NEXUS_REPOSITORY` | Name des Repositorys (erforderlich) |
| `HELM_NEXUS_USERNAME` | Benutzername (erforderlich) |
| `HELM_NEXUS_PASSWORD` | Passwort (erforderlich, Secret) |

## helm-publish-registry {#helm-publish-registry}

| | |
| --- | --- |
| Stage | publish (main und release) |
| Läuft, wenn | `HELM_OCI_REPOSITORY` gesetzt ist |
| Input | `helm-chart` / `tgz` |
| Ressourcen | `packages` (GitHub `packages: write`) |

Pusht das Chart in eine OCI-Registry (`helm registry login`, `helm push`).

| Variable | Beschreibung |
| --- | --- |
| `HELM_OCI_REPOSITORY` | Ziel, z. B. `ghcr.io/my-org/charts` (`oci://` optional; erforderlich) |
| `HELM_OCI_USERNAME` | Registry-Benutzer, Standard `GITHUB_ACTOR` für `ghcr.io` (Secret) |
| `HELM_OCI_PASSWORD` | Registry-Passwort / -Token, Standard `GITHUB_TOKEN` für `ghcr.io` (Secret) |

## helm-deploy {#helm-deploy}

| | |
| --- | --- |
| Stage | deploy (release) |
| Läuft, wenn | `MODULE_DEPLOYMENT_TYPE == "helm"` |
| Tools | `helm` |

Deployt ein Chart mit `helm upgrade --install --namespace <ns>`. Remote-Charts werden mit `helm show chart` /
`helm pull` aufgelöst. Der Step läuft im GitHub- / GitLab-Environment mit dem Namen des Deployment-Environments des
Moduls, siehe [Geschützte Environments](../security/environments.md).

| Variable | Beschreibung |
| --- | --- |
| `DEPLOYMENT_CHART` | zu deployendes Chart |
| `DEPLOYMENT_CHART_VERSION` | Chart-Version (veraltet) |
| `DEPLOYMENT_CHART_LOCAL_PATH` | lokaler Chart-Pfad, statt `DEPLOYMENT_CHART` |
| `DEPLOYMENT_NAMESPACE` | Ziel-Namespace, Standard ist die Projekt-UID (`NCI_PROJECT_UID`) |
| `DEPLOYMENT_ID` | Release-Kennung, Standard ist das Environment |
| `DEPLOYMENT_ENVIRONMENT` | Ziel-Environment |
| `KUBECONFIG_<ENV>_BASE64` / `KUBECONFIG_BASE64` | base64-kodierte kubeconfig; die Environment-spezifische gewinnt |
| `HELM_ARGS` | zusätzliche helm-Argumente |

## helmfile-lint {#helmfile-lint}

| | |
| --- | --- |
| Stage | lint |
| Läuft, wenn | `MODULE_DEPLOYMENT_TYPE == "helmfile"` |
| Tools | `helmfile` |

Führt `helmfile lint` aus.

## helmfile-deploy {#helmfile-deploy}

| | |
| --- | --- |
| Stage | deploy (release) |
| Läuft, wenn | `MODULE_DEPLOYMENT_TYPE == "helmfile"` |
| Tools | `helmfile` |

Führt `helmfile init --force` und `helmfile apply --namespace=<ns> --environment=<env> --suppress-diff` aus.

| Variable | Beschreibung |
| --- | --- |
| `DEPLOYMENT_NAMESPACE` | Ziel-Namespace, Standard ist die Projekt-UID (`NCI_PROJECT_UID`) |
| `DEPLOYMENT_ENVIRONMENT` | helmfile-Environment, Standard ist das Deployment-Environment des Steps |
| `KUBECONFIG_<ENV>_BASE64` / `KUBECONFIG_BASE64` | base64-kodierte kubeconfig |
| `HELMFILE_ARGS` | zusätzliche helmfile-Argumente |
