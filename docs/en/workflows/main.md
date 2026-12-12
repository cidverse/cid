# Main Workflow

`main` is the only builtin workflow. All generated pipelines use it;
the [workflow type](#workflow-types) decides which parts apply.

## Workflow types

The generator renders one CI workflow per type. The type is exposed to rules as `CID_WORKFLOW_TYPE`.

| Generated workflow | Type | Triggers (defaults) | Environment | Environments |
| --- | --- | --- | --- | --- |
| Main | `main` | push to the default branch (and `develop` if it exists), manual | `main` | – |
| Release | `release` | push of tags `v[0-9]+.[0-9]+.[0-9]+`, manual | `release` | `release-.*` |
| Pull Request | `pull-request` | pull / merge requests targeting the main branches | – | `pr-.*` |
| Nightly | `nightly` | weekly schedule (minute / hour derived from the repository id to spread load), manual | `nightly` | `nightly-.*` |

"Environment" is the environment of the steps that use its variables (only if it exists), see
[Protected environments](../security/environments.md). "Environments" is the pattern of deployment environments the
workflow plans steps for, see [Rules: environments](../concepts/rules.md#environments). Locally (`cid plan generate` / `execute`) the type is empty.

## Stages

| Stage | Stage rule | Actions |
| --- | --- | --- |
| `build` | – | `go-build`, `gradle-build`, `maven-build`, `dotnet-build`, `poetry-build`, `uv-build`, `npm-build`, `cargo-build`, `helm-build`, `hugo-build`, `rspress-build` |
| `test` | – | `go-test`, `gradle-test`, `maven-test`, `dotnet-test`, `poetry-test`, `uv-test`, `npm-test`, `cargo-test` |
| `lint` | type is not `release` | `golangci-lint`, `npm-lint`, `helm-lint`, `helmfile-lint`, `ansible-lint` |
| `package` | – | `syft-sbom` (release), `sbom-merge` (release), `maven-bundle-sign` (release) |
| `scan` | – | `betterleaks-scan`, `semgrep-scan`, `sonarqube-scan` |
| `publish` | type is `main` or `release` | `gradle-publish`, `maven-publish`, `helm-publish-nexus`, `helm-publish-registry`, `checksum-artifacts` (release, binaries), `sign-artifacts` (release, signable), `sigstore-sign` (release, signable), `changelog-generate` (release), `github-release-publish` (release), `gitlab-release-publish` (release), `github-pages-publish` (release), `gitlab-pages-publish` (release) |
| `deploy` | type is `release` | `ansible-deploy`, `helm-deploy`, `helmfile-deploy` |

Workflow action rules used above:

- **release**: `CID_WORKFLOW_TYPE == "release"`
- **binaries**: release and the project has a `gomod`, `cargo`, `gradle` or `maven` module of role `application`
- **signable**: release and the project has a module of a build system `syft-sbom` supports (`gomod`, `gradle`,
  `maven`, `npm`, `cargo`, `pyproject-poetry`, `pyproject-uv`, `dotnet`) with role `application` or `library`, so no SBOM is released unsigned

On top of that every action has its own rules (build system, required variables, host), see the
[action catalog](../actions/index.md).

Stages define the order of the CI stages and the publish / deploy barrier. Within the other stages, steps only wait for
the steps whose artifacts they consume, see [Pipeline model](../concepts/pipeline-model.md#dependencies).

## What runs when

| | main | pull-request | release | nightly |
| --- | --- | --- | --- | --- |
| build, test, scan | yes | yes | yes | yes |
| lint | yes | yes | – | yes |
| SBOMs (`syft-sbom`, `sbom-merge`) | – | – | yes | – |
| publish packages (maven / gradle / helm) | yes (snapshots) | – | yes | – |
| checksums, signing, changelog, release | – | – | yes | – |
| static sites: build | yes | yes | yes | yes |
| static sites: deploy to Pages | – | – | yes | – |
| deploy | – | – | yes | – |

## Registered but not in the workflow

These actions exist in the catalog (`cid action run <name>` works) but are not part of `main`:

| Action | Reason |
| --- | --- |
| `gitleaks-scan` | replaced by `betterleaks-scan` |
| `zizmor-scan` | disabled |
| `renovate-lint` | disabled |
| `codecov-upload` | disabled |
