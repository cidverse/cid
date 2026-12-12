# Helm and Helmfile

Helm charts are modules with `MODULE_BUILD_SYSTEM == "helm"` (a `Chart.yaml`). Deployments are modules with a deployment
type (`MODULE_DEPLOYMENT_TYPE`) of `helm` or `helmfile`.

## Deployment modules

repoanalyzer detects deployments from a helmfile or from **dotenv** deployment files (deployment spec `dotenv`). For
dotenv deployments, CID reads `.env-common` in the module directory and the module's deployment file. Their properties
(e.g. `DEPLOYMENT_CHART`, `DEPLOYMENT_NAMESPACE`) are merged into the action environment, and CI/CD variables take
precedence. Values can reference variables (placeholders are resolved against the action env) and can be encrypted
(`ENC[...]`, see [Secret management](../security/secret-management.md)).

## helm-build

| | |
| --- | --- |
| Stage | build |
| Tools | `helm` |
| Output | `helm-chart` / `tgz` |
| Run if changed | `**/*` in the chart directory (GitLab merge requests) |

Runs `helm dependency build` and `helm package`. A chart version of `0.0.0` is replaced with the branch / tag name
(`NCI_COMMIT_REF_NAME`).

## helm-lint

| | |
| --- | --- |
| Stage | lint |
| Tools | `helm` |

Runs `helm dependency build` and `helm lint . --strict`.

## helm-publish-nexus

| | |
| --- | --- |
| Stage | publish (main and release) |
| Runs when | `HELM_NEXUS_URL` is set |
| Input | `helm-chart` / `tgz` |

Uploads the packaged chart to a Nexus Helm repository.

| Variable | Description |
| --- | --- |
| `HELM_NEXUS_URL` | Nexus server URL (required) |
| `HELM_NEXUS_REPOSITORY` | repository name (required) |
| `HELM_NEXUS_USERNAME` | username (required) |
| `HELM_NEXUS_PASSWORD` | password (required, secret) |

## helm-publish-registry

| | |
| --- | --- |
| Stage | publish (main and release) |
| Runs when | `HELM_OCI_REPOSITORY` is set |
| Input | `helm-chart` / `tgz` |
| Resources | `packages` (GitHub `packages: write`) |

Pushes the chart to an OCI registry (`helm registry login`, `helm push`).

| Variable | Description |
| --- | --- |
| `HELM_OCI_REPOSITORY` | target, e.g. `ghcr.io/my-org/charts` (`oci://` optional; required) |
| `HELM_OCI_USERNAME` | registry user, defaults to `GITHUB_ACTOR` for `ghcr.io` (secret) |
| `HELM_OCI_PASSWORD` | registry password / token, defaults to `GITHUB_TOKEN` for `ghcr.io` (secret) |

## helm-deploy

| | |
| --- | --- |
| Stage | deploy (release) |
| Runs when | `MODULE_DEPLOYMENT_TYPE == "helm"` |
| Tools | `helm` |

Deploys a chart with `helm upgrade --install --namespace <ns>`. Remote charts are resolved with `helm show chart` /
`helm pull`. The step runs in the GitHub / GitLab environment named like the module's deployment environment, see [Protected environments](../security/environments.md).

| Variable | Description |
| --- | --- |
| `DEPLOYMENT_CHART` | chart to deploy |
| `DEPLOYMENT_CHART_VERSION` | chart version (deprecated) |
| `DEPLOYMENT_CHART_LOCAL_PATH` | local chart path, instead of `DEPLOYMENT_CHART` |
| `DEPLOYMENT_NAMESPACE` | target namespace, defaults to the project uid (`NCI_PROJECT_UID`) |
| `DEPLOYMENT_ID` | release identifier, defaults to the environment |
| `DEPLOYMENT_ENVIRONMENT` | target environment |
| `KUBECONFIG_<ENV>_BASE64` / `KUBECONFIG_BASE64` | base64 kubeconfig; the environment specific one wins |
| `HELM_ARGS` | additional helm arguments |

## helmfile-lint

| | |
| --- | --- |
| Stage | lint |
| Runs when | `MODULE_DEPLOYMENT_TYPE == "helmfile"` |
| Tools | `helmfile` |

Runs `helmfile lint`.

## helmfile-deploy

| | |
| --- | --- |
| Stage | deploy (release) |
| Runs when | `MODULE_DEPLOYMENT_TYPE == "helmfile"` |
| Tools | `helmfile` |

Runs `helmfile init --force` and `helmfile apply --namespace=<ns> --environment=<env> --suppress-diff`.

| Variable | Description |
| --- | --- |
| `DEPLOYMENT_NAMESPACE` | target namespace, defaults to the project uid (`NCI_PROJECT_UID`) |
| `DEPLOYMENT_ENVIRONMENT` | helmfile environment, defaults to the step's deployment environment |
| `KUBECONFIG_<ENV>_BASE64` / `KUBECONFIG_BASE64` | base64 kubeconfig |
| `HELMFILE_ARGS` | additional helmfile arguments |
