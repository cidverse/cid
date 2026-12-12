# Action Catalog

All builtin actions. `cid action list` prints the catalog of the installed CID version.

- **Scope**: `module` = one step per matching module, `project` = one step per repository.
- **Stage**: where the [main workflow](../workflows/main.md) runs it; `–` = registered but not in the workflow.

## By ecosystem

| Page | Actions |
| --- | --- |
| [Go](go.md) | `go-build`, `go-test`, `golangci-lint` |
| [Java (Gradle, Maven)](java.md) | `gradle-build`, `gradle-test`, `gradle-publish`, `maven-build`, `maven-test`, `maven-publish`, `maven-bundle-sign` |
| [.NET](dotnet.md) | `dotnet-build`, `dotnet-test` |
| [Python (Poetry, uv)](python.md) | `poetry-build`, `poetry-test`, `uv-build`, `uv-test` |
| [JavaScript (npm)](javascript.md) | `npm-build`, `npm-test`, `npm-lint` |
| [Static sites and Pages](static-sites.md) | `hugo-build`, `rspress-build`, `github-pages-publish`, `gitlab-pages-publish` |
| [Rust](rust.md) | `cargo-build`, `cargo-test` |
| [Helm and Helmfile](helm.md) | `helm-build`, `helm-lint`, `helm-publish-nexus`, `helm-publish-registry`, `helm-deploy`, `helmfile-lint`, `helmfile-deploy` |
| [Ansible](ansible.md) | `ansible-lint`, `ansible-deploy` |
| [Security and quality scanning](scanning.md) | `betterleaks-scan`, `gitleaks-scan`, `semgrep-scan`, `trivyfs-scan`, `sonarqube-scan`, `zizmor-scan`, `renovate-lint`, `codecov-upload` |
| [SBOM](sbom.md) | `syft-sbom`, `sbom-merge` |
| [Release](release.md) | `checksum-artifacts`, `sign-artifacts`, `sigstore-sign`, `changelog-generate`, `github-release-publish`, `gitlab-release-publish` |

## All actions

| Action | Category | Scope | Stage | Runs when |
| --- | --- | --- | --- | --- |
| `ansible-deploy` | deployment | module | deploy | `MODULE_BUILD_SYSTEM == "ansible"` |
| `ansible-lint` | sast | module | lint | `MODULE_BUILD_SYSTEM == "ansible"` |
| `betterleaks-scan` | sast | project | scan | branch build of a project with modules |
| `cargo-build` | build | module | build | `cargo` |
| `cargo-test` | test | module | test | `cargo` |
| `changelog-generate` | build | project | publish | release |
| `checksum-artifacts` | publish | project | publish | release with an application module that builds binaries |
| `codecov-upload` | sast | project | – | `CODECOV_TOKEN` set |
| `dotnet-build` | build | module | build | `dotnet` |
| `dotnet-test` | test | module | test | `dotnet` |
| `github-pages-publish` | publish | project | publish | release, GitHub repository with a `hugo` / `rspress` module |
| `github-release-publish` | publish | project | publish | release, repository on github.com |
| `gitlab-pages-publish` | publish | project | publish | release, GitLab repository with a `hugo` / `rspress` module |
| `gitlab-release-publish` | publish | project | publish | release, repository on gitlab.com |
| `gitleaks-scan` | sast | project | – | branch build of a project with modules |
| `go-build` | build | module | build | `gomod` |
| `go-test` | test | module | test | `gomod` |
| `golangci-lint` | sast | module | lint | `gomod` |
| `gradle-build` | build | module | build | `gradle` |
| `gradle-publish` | publish | module | publish | `gradle` and a `MAVEN_REPO_*URL` set |
| `gradle-test` | test | module | test | `gradle` |
| `helm-build` | build | module | build | `helm` |
| `helm-deploy` | deploy | module | deploy | deployment type `helm` |
| `helm-lint` | sast | module | lint | `helm` |
| `helm-publish-nexus` | publish | module | publish | `helm` and `HELM_NEXUS_URL` set |
| `helm-publish-registry` | publish | module | publish | `helm` and `HELM_OCI_REPOSITORY` set |
| `helmfile-deploy` | deploy | module | deploy | deployment type `helmfile` |
| `helmfile-lint` | sast | module | lint | deployment type `helmfile` |
| `hugo-build` | build | module | build | `hugo` |
| `maven-build` | build | module | build | `maven` |
| `maven-bundle-sign` | publish | module | package | release, `gradle` / `maven` |
| `maven-publish` | publish | module | publish | `maven` and `MAVEN_REPO_URL` set |
| `maven-test` | test | module | test | `maven` |
| `npm-build` | build | module | build | `npm` |
| `npm-lint` | lint | module | lint | `npm` |
| `npm-test` | test | module | test | `npm` |
| `poetry-build` | build | module | build | `pyproject-poetry` |
| `poetry-test` | test | module | test | `pyproject-poetry` |
| `renovate-lint` | sast | project | – | renovate config present |
| `rspress-build` | build | module | build | `rspress` |
| `sbom-merge` | sbom | module | package | release, SBOM build systems, application / library modules |
| `semgrep-scan` | sast | project | scan | branch build of a project with a module that is not a static site |
| `sign-artifacts` | publish | project | publish | release, `GPG_PRIVATE_KEY` set |
| `sigstore-sign` | publish | project | publish | release on github.com / gitlab.com, no `GPG_PRIVATE_KEY`, `CID_SIGSTORE_SIGN != "false"` |
| `sonarqube-scan` | sast | project | scan | branch build with `SONAR_TOKEN` set, of a project with a module that is not a static site |
| `syft-sbom` | sbom | module | package | release, SBOM build systems, application / library modules |
| `trivyfs-scan` | sast | project | scan | branch build of a project with modules |
| `uv-build` | build | module | build | `pyproject-uv` |
| `uv-test` | test | module | test | `pyproject-uv` |
| `zizmor-scan` | sast | project | – | GitHub workflows in a GitHub repository |

Build system values refer to `MODULE_BUILD_SYSTEM`; "release" means `CID_WORKFLOW_TYPE == "release"` (workflow action
rule), "branch build" means `NCI_COMMIT_REF_TYPE == "branch"`.

## Configuring actions

Actions read their configuration from the environment variables they declare in `access.env` (CI/CD variables,
`cid.yml` `env:`, `.env` locally); each action page lists them. Only declared variables and `NCI_*` reach an action.
How declared variables reach generated GitHub / GitLab jobs is described in
[Environment variables](../configuration/environment-variables.md#action-environment).

Rules are evaluated when the pipeline is rendered: setting a variable that enables an action (e.g. `SONAR_TOKEN`)
takes effect with the next render.
