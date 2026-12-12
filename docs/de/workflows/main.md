# Main-Workflow

`main` ist der einzige eingebaute Workflow. Alle erzeugten Pipelines
nutzen ihn; der [Workflow-Typ](#workflow-types) entscheidet, welche Teile greifen.

## Workflow-Typen {#workflow-types}

Der Generator rendert einen CI-Workflow pro Typ. Der Typ steht Regeln als `CID_WORKFLOW_TYPE` zur Verfügung.

| Erzeugter Workflow | Typ | Auslöser (Standard) | Environment | Environments |
| --- | --- | --- | --- | --- |
| Main | `main` | Push auf den Default-Branch (und `develop`, falls vorhanden), manuell | `main` | – |
| Release | `release` | Push von Tags `v[0-9]+.[0-9]+.[0-9]+`, manuell | `release` | `release-.*` |
| Pull Request | `pull-request` | Pull / Merge Requests auf die Haupt-Branches | – | `pr-.*` |
| Nightly | `nightly` | wöchentlicher Zeitplan (Minute / Stunde aus der Repository-ID abgeleitet, um die Last zu verteilen), manuell | `nightly` | `nightly-.*` |

„Environment“ ist das Environment der Steps, die seine Variablen verwenden (nur wenn es existiert), siehe
[Geschützte Environments](../security/environments.md). „Environments“ ist das Muster der Deployment-Environments,
für die der Workflow Steps plant, siehe [Regeln: Environments](../concepts/rules.md#environments). Lokal (`cid plan generate` / `execute`) ist der Typ leer.

## Stages {#stages}

| Stage | Stage-Regel | Actions |
| --- | --- | --- |
| `build` | – | `go-build`, `gradle-build`, `maven-build`, `dotnet-build`, `poetry-build`, `uv-build`, `npm-build`, `cargo-build`, `helm-build`, `hugo-build`, `rspress-build` |
| `test` | – | `go-test`, `gradle-test`, `maven-test`, `dotnet-test`, `poetry-test`, `uv-test`, `npm-test`, `cargo-test` |
| `lint` | Typ ist nicht `release` | `golangci-lint`, `npm-lint`, `helm-lint`, `helmfile-lint`, `ansible-lint` |
| `package` | – | `syft-sbom` (release), `sbom-merge` (release), `maven-bundle-sign` (release) |
| `scan` | – | `betterleaks-scan`, `semgrep-scan`, `sonarqube-scan` |
| `publish` | Typ ist `main` oder `release` | `gradle-publish`, `maven-publish`, `helm-publish-nexus`, `helm-publish-registry`, `checksum-artifacts` (release, binaries), `sign-artifacts` (release, signable), `sigstore-sign` (release, signable), `changelog-generate` (release), `github-release-publish` (release), `gitlab-release-publish` (release), `github-pages-publish` (release), `gitlab-pages-publish` (release) |
| `deploy` | Typ ist `release` | `ansible-deploy`, `helm-deploy`, `helmfile-deploy` |

Oben verwendete Action-Regeln des Workflows:

- **release**: `CID_WORKFLOW_TYPE == "release"`
- **binaries**: Release, und das Projekt hat ein Modul vom Typ `gomod`, `cargo`, `gradle` oder `maven` mit der Rolle `application`
- **signable**: Release, und das Projekt hat ein Modul eines Build-Systems, das `syft-sbom` unterstützt (`gomod`,
  `gradle`, `maven`, `npm`, `cargo`, `pyproject-poetry`, `pyproject-uv`, `dotnet`) mit der Rolle `application` oder `library`, damit keine SBOM unsigniert
  veröffentlicht wird

Zusätzlich hat jede Action eigene Regeln (Build-System, benötigte Variablen, Host), siehe den
[Action-Katalog](../actions/index.md).

Stages legen die Reihenfolge der CI-Stages und die Publish- / Deploy-Barriere fest. Innerhalb der anderen Stages
warten Steps nur auf die Steps, deren Artefakte sie konsumieren, siehe [Pipeline-Modell](../concepts/pipeline-model.md#dependencies).

## Was wann läuft {#what-runs-when}

| | main | pull-request | release | nightly |
| --- | --- | --- | --- | --- |
| Build, Test, Scan | ja | ja | ja | ja |
| Lint | ja | ja | – | ja |
| SBOMs (`syft-sbom`, `sbom-merge`) | – | – | ja | – |
| Pakete veröffentlichen (maven / gradle / helm) | ja (Snapshots) | – | ja | – |
| Checksummen, Signierung, Changelog, Release | – | – | ja | – |
| Statische Sites: Build | ja | ja | ja | ja |
| Statische Sites: Deployment auf Pages | – | – | ja | – |
| Deploy | – | – | ja | – |

## Registriert, aber nicht im Workflow {#registered-but-not-in-the-workflow}

Diese Actions sind im Katalog vorhanden (`cid action run <name>` funktioniert), aber nicht Teil von `main`:

| Action | Grund |
| --- | --- |
| `gitleaks-scan` | ersetzt durch `betterleaks-scan` |
| `zizmor-scan` | deaktiviert |
| `renovate-lint` | deaktiviert |
| `codecov-upload` | deaktiviert |
