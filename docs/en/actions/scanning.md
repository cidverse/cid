# Security and Quality Scanning

Scanners run once per project in the `scan` stage (all workflow types). Their SARIF reports are uploaded to GitHub code
scanning or converted to GitLab code quality reports, see [Artifacts](../concepts/artifacts.md#reports-in-the-ci-ui).

| Action | In `main` workflow | Runs when |
| --- | --- | --- |
| [`betterleaks-scan`](#betterleaks-scan) | yes | branch build, project has modules |
| [`semgrep-scan`](#semgrep-scan) | yes | branch build, project has a module that is not a static site |
| [`trivyfs-scan`](#trivyfs-scan) | no (disabled) | branch build, project has modules |
| [`sonarqube-scan`](#sonarqube-scan) | yes | branch build, `SONAR_TOKEN` set |
| [`gitleaks-scan`](#gitleaks-scan) | no (replaced by betterleaks) | branch build, project has modules |
| [`zizmor-scan`](#zizmor-scan) | no | GitHub repository with workflow files |
| [`renovate-lint`](#renovate-lint) | no | renovate config present |
| [`codecov-upload`](#codecov-upload) | no | `CODECOV_TOKEN` set |

## betterleaks-scan

Secret scanning of the **git history** (not only the working tree) with Betterleaks:
`betterleaks git . --report-format=sarif --redact=85 --exit-code=0`. Findings are reported, they don't fail the job;
secrets are 85 % redacted in the report.

| | |
| --- | --- |
| Tools | `betterleaks` |
| Output | `report`: `sarif` |

## semgrep-scan

SAST with [semgrep](https://semgrep.dev/): `semgrep ci` with SARIF output, metrics off, `.dist` / `.tmp` excluded.

| Variable | Description |
| --- | --- |
| `SEMGREP_RULES` | whitespace-separated rule configs (`--config`), default `p/ci`; ignored with `SEMGREP_APP_TOKEN` |
| `SEMGREP_APP_TOKEN` | Semgrep AppSec Platform token (secret); the platform's policies are used instead of `SEMGREP_RULES` |

Network: `semgrep.dev`. Output: `report` / `sarif`.

## trivyfs-scan

Vulnerability and misconfiguration scanning of the repository with [Trivy](https://trivy.dev/):
`trivy fs . --severity MEDIUM,HIGH,CRITICAL --format sarif`. The vulnerability databases are pulled from
`mirror.gcr.io`, which an operator can replace with a `trivy-db` [mirror](../app/operator-config.md).

## sonarqube-scan

Runs `sonar-scanner` against SonarQube / SonarCloud, with branch and merge request information from the CI
environment. It consumes the test, coverage and SARIF reports of the build (`junit`, `cobertura`, `jacoco`, `trx`,
`go-coverage`, `sarif`), so it depends on the test and lint steps.

| Variable | Description |
| --- | --- |
| `SONAR_TOKEN` | authentication token (required, secret) |
| `SONAR_HOST_URL` | server URL (SonarCloud by default) |
| `SONAR_ORGANIZATION` | organization |
| `SONAR_PROJECTKEY` | project key |
| `SONAR_DEFAULT_BRANCH` | default branch |
| `SONAR_REGION` | switch to the US SonarCloud instance |

Network: `sonarcloud.io`, `api.sonarcloud.io`, `scanner.sonarcloud.io`. A self-hosted `SONAR_HOST_URL` is not added to the
allow list automatically.

## gitleaks-scan

Secret scanning with Gitleaks, superseded by `betterleaks-scan`. Output: `report` / `sarif`.

## zizmor-scan

Static analysis of GitHub Actions workflows with [zizmor](https://woodruffw.github.io/zizmor/).

| Variable | Description |
| --- | --- |
| `GH_HOSTNAME` | GitHub host for online audits |
| `GH_TOKEN` | token for online audits, takes precedence over `GITHUB_TOKEN` |
| `GITHUB_TOKEN` | set by GitHub Actions |
| `ZIZMOR_OFFLINE` | run offline |

## renovate-lint

Validates the Renovate configuration: `renovate-config-validator --strict .`.

## codecov-upload

Uploads `junit`, `jacoco` and `cobertura` reports to Codecov. Requires `CODECOV_TOKEN` (secret).
