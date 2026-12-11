# Security and Quality Scanning

Scanners run once per project in the `scan` stage (all workflow types, `virustotal-scan` only in release workflows). Their SARIF reports are uploaded to GitHub code
scanning or converted to GitLab code quality reports, see [Artifacts](../concepts/artifacts.md#reports-in-the-ci-ui).

| Action | In `main` workflow | Runs when |
| --- | --- | --- |
| [`betterleaks-scan`](#betterleaks-scan) | yes | branch build, project has modules |
| [`semgrep-scan`](#semgrep-scan) | yes | branch build, project has a module that is not a static site |
| [`trivyfs-scan`](#trivyfs-scan) | no (disabled) | branch build, project has modules |
| [`sonarqube-scan`](#sonarqube-scan) | yes | branch build, `SONAR_TOKEN` set, project has a module that is not a static site |
| [`virustotal-scan`](#virustotal-scan) | yes | release workflow with binaries, `VIRUSTOTAL_API_KEY` set |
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

## virustotal-scan

Uploads every `binary` artifact to [VirusTotal](https://www.virustotal.com/) before the release is published (release
workflows of projects with an application module built by Go, Cargo, Gradle or Maven). The step depends on the build
steps, and the `publish` stage waits for it, so a failed scan stops the release. Binaries that VirusTotal already knows
(same SHA-256, e.g. on a re-run) are not uploaded again; their latest analysis is used. Files above 32 MB are uploaded
through an upload URL (VirusTotal limit: 650 MB).

The scan fails when more engines than `VIRUSTOTAL_MAX_MALICIOUS` flag a binary as malicious. The engine counts map to
the [verdict](#malware-scan-reports): `malicious` above the threshold, `suspicious` for any other detection, `clean`
otherwise (`unknown` without any engine verdict). The results are stored as malware scan report
`virustotal.malware-scan.json`, with a link to the live VirusTotal analysis per binary.

Uploaded files are shared with VirusTotal's partners and premium users. Only enable this for binaries that are
published anyway.

| Variable | Description |
| --- | --- |
| `VIRUSTOTAL_API_KEY` | API key (secret); the action is skipped when not set |
| `VIRUSTOTAL_MAX_MALICIOUS` | number of `malicious` verdicts tolerated per binary, default `2` |
| `VIRUSTOTAL_TIMEOUT` | time to wait for all analyses (Go duration), default `20m` |

The public API allows 4 requests per minute: results are polled every 30 seconds, and rate-limited requests are retried
after a minute. Network: `www.virustotal.com`. Output: `report` / `malware-scan`.

### Malware scan reports

Malware scanners store their results in one scanner-independent format, `report` / `malware-scan`, as
`<scanner>.malware-scan.json` in the `root` module. Consumers declare this single input and pick up every scanner;
[`changelog-generate`](./release.md#changelog-generate) renders them into the release notes.

```json
{
  "scanner": { "id": "virustotal", "name": "VirusTotal", "url": "https://www.virustotal.com" },
  "scanned_at": "2026-12-11T10:00:00Z",
  "results": [
    {
      "name": "linux_amd64",
      "module": "app",
      "sha256": "<sha256>",
      "verdict": "clean",
      "link": "https://www.virustotal.com/gui/file/<sha256>",
      "stats": { "malicious": 0, "suspicious": 0, "undetected": 70, "harmless": 0 },
      "detections": []
    }
  ]
}
```

| Field | Description |
| --- | --- |
| `name` | release asset name of the binary |
| `verdict` | `clean`, `suspicious`, `malicious` or `unknown`, decided by the scanner |
| `link` | page with the current analysis; empty for scanners without one (e.g. local scanners) |
| `stats` | engine counts, multi-engine scanners only |
| `detections` | `engine`, `category`, `result` of every engine that flagged the file |

The release notes show no detection counts, because they change over time and would go stale. Results with a `link` are
linked to the live analysis; results without one show the verdict, marked as the result at release time:

```md
## Malware Scans

### VirusTotal

Links show the current analysis; results can change over time.

| File | SHA-256 | Result |
| --- | --- | --- |
| `linux_amd64` | `<sha256>` | [analysis](https://www.virustotal.com/gui/file/<sha256>) |
```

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
