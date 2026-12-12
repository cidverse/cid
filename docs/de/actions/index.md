# Action-Katalog

Alle eingebauten Actions. `cid action list` gibt den Katalog der installierten CID-Version aus.

- **Scope**: `module` = ein Step pro passendem Modul, `project` = ein Step pro Repository.
- **Stage**: wo der [Main-Workflow](../workflows/main.md) sie ausführt; `–` = registriert, aber nicht im Workflow.

## Nach Ökosystem {#by-ecosystem}

| Seite | Actions |
| --- | --- |
| [Go](go.md) | `go-build`, `go-test`, `golangci-lint` |
| [Java (Gradle, Maven)](java.md) | `gradle-build`, `gradle-test`, `gradle-publish`, `maven-build`, `maven-test`, `maven-publish`, `maven-bundle-sign` |
| [.NET](dotnet.md) | `dotnet-build`, `dotnet-test` |
| [Python (Poetry, uv)](python.md) | `poetry-build`, `poetry-test`, `uv-build`, `uv-test` |
| [JavaScript (npm)](javascript.md) | `npm-build`, `npm-test`, `npm-lint` |
| [Statische Sites und Pages](static-sites.md) | `hugo-build`, `rspress-build`, `github-pages-publish`, `gitlab-pages-publish` |
| [Rust](rust.md) | `cargo-build`, `cargo-test` |
| [Helm und Helmfile](helm.md) | `helm-build`, `helm-lint`, `helm-publish-nexus`, `helm-publish-registry`, `helm-deploy`, `helmfile-lint`, `helmfile-deploy` |
| [Ansible](ansible.md) | `ansible-lint`, `ansible-deploy` |
| [Sicherheits- und Qualitätsscans](scanning.md) | `betterleaks-scan`, `gitleaks-scan`, `semgrep-scan`, `trivyfs-scan`, `sonarqube-scan`, `zizmor-scan`, `renovate-lint`, `codecov-upload` |
| [SBOM](sbom.md) | `syft-sbom`, `sbom-merge` |
| [Release](release.md) | `checksum-artifacts`, `sign-artifacts`, `sigstore-sign`, `changelog-generate`, `github-release-publish`, `gitlab-release-publish` |

## Alle Actions {#all-actions}

| Action | Kategorie | Scope | Stage | Läuft, wenn |
| --- | --- | --- | --- | --- |
| `ansible-deploy` | deployment | module | deploy | `MODULE_BUILD_SYSTEM == "ansible"` |
| `ansible-lint` | sast | module | lint | `MODULE_BUILD_SYSTEM == "ansible"` |
| `betterleaks-scan` | sast | project | scan | Branch-Build eines Projekts mit Modulen |
| `cargo-build` | build | module | build | `cargo` |
| `cargo-test` | test | module | test | `cargo` |
| `changelog-generate` | build | project | publish | Release |
| `checksum-artifacts` | publish | project | publish | Release mit einem Anwendungsmodul, das Binaries baut |
| `codecov-upload` | sast | project | – | `CODECOV_TOKEN` gesetzt |
| `dotnet-build` | build | module | build | `dotnet` |
| `dotnet-test` | test | module | test | `dotnet` |
| `github-pages-publish` | publish | project | publish | Release, GitHub-Repository mit einem `hugo`- / `rspress`-Modul |
| `github-release-publish` | publish | project | publish | Release, Repository auf github.com |
| `gitlab-pages-publish` | publish | project | publish | Release, GitLab-Repository mit einem `hugo`- / `rspress`-Modul |
| `gitlab-release-publish` | publish | project | publish | Release, Repository auf gitlab.com |
| `gitleaks-scan` | sast | project | – | Branch-Build eines Projekts mit Modulen |
| `go-build` | build | module | build | `gomod` |
| `go-test` | test | module | test | `gomod` |
| `golangci-lint` | sast | module | lint | `gomod` |
| `gradle-build` | build | module | build | `gradle` |
| `gradle-publish` | publish | module | publish | `gradle` und eine `MAVEN_REPO_*URL` gesetzt |
| `gradle-test` | test | module | test | `gradle` |
| `helm-build` | build | module | build | `helm` |
| `helm-deploy` | deploy | module | deploy | Deployment-Typ `helm` |
| `helm-lint` | sast | module | lint | `helm` |
| `helm-publish-nexus` | publish | module | publish | `helm` und `HELM_NEXUS_URL` gesetzt |
| `helm-publish-registry` | publish | module | publish | `helm` und `HELM_OCI_REPOSITORY` gesetzt |
| `helmfile-deploy` | deploy | module | deploy | Deployment-Typ `helmfile` |
| `helmfile-lint` | sast | module | lint | Deployment-Typ `helmfile` |
| `hugo-build` | build | module | build | `hugo` |
| `maven-build` | build | module | build | `maven` |
| `maven-bundle-sign` | publish | module | package | Release, `gradle` / `maven` |
| `maven-publish` | publish | module | publish | `maven` und `MAVEN_REPO_URL` gesetzt |
| `maven-test` | test | module | test | `maven` |
| `npm-build` | build | module | build | `npm` |
| `npm-lint` | lint | module | lint | `npm` |
| `npm-test` | test | module | test | `npm` |
| `poetry-build` | build | module | build | `pyproject-poetry` |
| `poetry-test` | test | module | test | `pyproject-poetry` |
| `renovate-lint` | sast | project | – | Renovate-Konfiguration vorhanden |
| `rspress-build` | build | module | build | `rspress` |
| `sbom-merge` | sbom | module | package | Release, SBOM-Build-Systeme, Anwendungs- / Bibliotheksmodule |
| `semgrep-scan` | sast | project | scan | Branch-Build eines Projekts mit einem Modul, das keine statische Seite ist |
| `sign-artifacts` | publish | project | publish | Release, `GPG_PRIVATE_KEY` gesetzt |
| `sigstore-sign` | publish | project | publish | Release auf github.com / gitlab.com, kein `GPG_PRIVATE_KEY`, `CID_SIGSTORE_SIGN != "false"` |
| `sonarqube-scan` | sast | project | scan | Branch-Build mit gesetztem `SONAR_TOKEN` eines Projekts mit einem Modul, das keine statische Seite ist |
| `syft-sbom` | sbom | module | package | Release, SBOM-Build-Systeme, Anwendungs- / Bibliotheksmodule |
| `trivyfs-scan` | sast | project | scan | Branch-Build eines Projekts mit Modulen |
| `uv-build` | build | module | build | `pyproject-uv` |
| `uv-test` | test | module | test | `pyproject-uv` |
| `zizmor-scan` | sast | project | – | GitHub-Workflows in einem GitHub-Repository |

Build-System-Werte beziehen sich auf `MODULE_BUILD_SYSTEM`; „Release“ bedeutet `CID_WORKFLOW_TYPE == "release"`
(Action-Regel des Workflows), „Branch-Build“ bedeutet `NCI_COMMIT_REF_TYPE == "branch"`.

## Actions konfigurieren {#configuring-actions}

Actions lesen ihre Konfiguration aus den Umgebungsvariablen, die sie in `access.env` deklarieren (CI/CD-Variablen,
`env:` der `cid.yml`, lokal `.env`); jede Action-Seite listet sie. Nur deklarierte Variablen und `NCI_*` erreichen
eine Action. Wie deklarierte Variablen in erzeugte GitHub- / GitLab-Jobs gelangen, steht unter
[Umgebungsvariablen](../configuration/environment-variables.md#action-environment).

Regeln werden beim Rendern der Pipeline ausgewertet: Das Setzen einer Variablen, die eine Action aktiviert (z. B.
`SONAR_TOKEN`), wirkt mit dem nächsten Rendern.
