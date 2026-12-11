# Sicherheits- und Qualitätsscans

Scanner laufen einmal pro Projekt in der Stage `scan` (alle Workflow-Typen). Ihre SARIF-Reports werden zu GitHub Code
Scanning hochgeladen oder in GitLab-Code-Quality-Reports umgewandelt, siehe
[Artefakte](../concepts/artifacts.md#reports-in-the-ci-ui).

| Action | Im `main`-Workflow | Läuft, wenn |
| --- | --- | --- |
| [`betterleaks-scan`](#betterleaks-scan) | ja | Branch-Build, Projekt hat Module |
| [`semgrep-scan`](#semgrep-scan) | ja | Branch-Build, Projekt hat ein Modul, das keine statische Seite ist |
| [`trivyfs-scan`](#trivyfs-scan) | nein (deaktiviert) | Branch-Build, Projekt hat Module |
| [`sonarqube-scan`](#sonarqube-scan) | ja | Branch-Build, `SONAR_TOKEN` gesetzt |
| [`gitleaks-scan`](#gitleaks-scan) | nein (ersetzt durch betterleaks) | Branch-Build, Projekt hat Module |
| [`zizmor-scan`](#zizmor-scan) | nein | GitHub-Repository mit Workflow-Dateien |
| [`renovate-lint`](#renovate-lint) | nein | Renovate-Konfiguration vorhanden |
| [`codecov-upload`](#codecov-upload) | nein | `CODECOV_TOKEN` gesetzt |

## betterleaks-scan {#betterleaks-scan}

Secret-Scan der **git-Historie** (nicht nur des Working Trees) mit Betterleaks:
`betterleaks git . --report-format=sarif --redact=85 --exit-code=0`. Funde werden gemeldet, lassen den Job aber nicht
fehlschlagen; Secrets werden im Report zu 85 % geschwärzt.

| | |
| --- | --- |
| Tools | `betterleaks` |
| Output | `report`: `sarif` |

## semgrep-scan {#semgrep-scan}

SAST mit [semgrep](https://semgrep.dev/): `semgrep ci` mit SARIF-Ausgabe, Metriken aus, `.dist` / `.tmp`
ausgeschlossen.

| Variable | Beschreibung |
| --- | --- |
| `SEMGREP_RULES` | durch Leerzeichen getrennte Regelkonfigurationen (`--config`), Standard `p/ci`; ignoriert mit `SEMGREP_APP_TOKEN` |
| `SEMGREP_APP_TOKEN` | Token der Semgrep AppSec Platform (Secret); statt `SEMGREP_RULES` werden die Policies der Plattform verwendet |

Netzwerk: `semgrep.dev`. Output: `report` / `sarif`.

## trivyfs-scan {#trivyfs-scan}

Scan des Repositorys auf Schwachstellen und Fehlkonfigurationen mit [Trivy](https://trivy.dev/):
`trivy fs . --severity MEDIUM,HIGH,CRITICAL --format sarif`. Die Schwachstellen-Datenbanken werden von
`mirror.gcr.io` geladen, was ein Betreiber durch einen `trivy-db`-[Mirror](../app/operator-config.md) ersetzen kann.

## sonarqube-scan {#sonarqube-scan}

Führt `sonar-scanner` gegen SonarQube / SonarCloud aus, mit Branch- und Merge-Request-Informationen aus der
CI-Umgebung. Es konsumiert die Test-, Coverage- und SARIF-Reports des Builds (`junit`, `cobertura`, `jacoco`, `trx`,
`go-coverage`, `sarif`) und hängt daher von den Test- und Lint-Steps ab.

| Variable | Beschreibung |
| --- | --- |
| `SONAR_TOKEN` | Authentifizierungstoken (erforderlich, Secret) |
| `SONAR_HOST_URL` | Server-URL (standardmäßig SonarCloud) |
| `SONAR_ORGANIZATION` | Organisation |
| `SONAR_PROJECTKEY` | Projekt-Key |
| `SONAR_DEFAULT_BRANCH` | Default-Branch |
| `SONAR_REGION` | auf die US-Instanz von SonarCloud wechseln |

Netzwerk: `sonarcloud.io`, `api.sonarcloud.io`, `scanner.sonarcloud.io`. Eine selbst betriebene `SONAR_HOST_URL` wird
nicht automatisch zur Allowlist hinzugefügt.

## gitleaks-scan {#gitleaks-scan}

Secret-Scan mit Gitleaks, abgelöst durch `betterleaks-scan`. Output: `report` / `sarif`.

## zizmor-scan {#zizmor-scan}

Statische Analyse von GitHub-Actions-Workflows mit [zizmor](https://woodruffw.github.io/zizmor/).

| Variable | Beschreibung |
| --- | --- |
| `GH_HOSTNAME` | GitHub-Host für Online-Audits |
| `GH_TOKEN` | Token für Online-Audits, hat Vorrang vor `GITHUB_TOKEN` |
| `GITHUB_TOKEN` | von GitHub Actions gesetzt |
| `ZIZMOR_OFFLINE` | offline ausführen |

## renovate-lint {#renovate-lint}

Prüft die Renovate-Konfiguration: `renovate-config-validator --strict .`.

## codecov-upload {#codecov-upload}

Lädt `junit`-, `jacoco`- und `cobertura`-Reports zu Codecov hoch. Erfordert `CODECOV_TOKEN` (Secret).
