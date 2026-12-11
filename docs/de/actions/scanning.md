# Sicherheits- und Qualitätsscans

Scanner laufen einmal pro Projekt in der Stage `scan` (alle Workflow-Typen, `virustotal-scan` nur in Release-Workflows). Ihre SARIF-Reports werden zu GitHub Code
Scanning hochgeladen oder in GitLab-Code-Quality-Reports umgewandelt, siehe
[Artefakte](../concepts/artifacts.md#reports-in-the-ci-ui).

| Action | Im `main`-Workflow | Läuft, wenn |
| --- | --- | --- |
| [`betterleaks-scan`](#betterleaks-scan) | ja | Branch-Build, Projekt hat Module |
| [`semgrep-scan`](#semgrep-scan) | ja | Branch-Build, Projekt hat ein Modul, das keine statische Seite ist |
| [`trivyfs-scan`](#trivyfs-scan) | nein (deaktiviert) | Branch-Build, Projekt hat Module |
| [`sonarqube-scan`](#sonarqube-scan) | ja | Branch-Build, `SONAR_TOKEN` gesetzt, Projekt hat ein Modul, das keine statische Seite ist |
| [`virustotal-scan`](#virustotal-scan) | ja | Release-Workflow mit Binaries, `VIRUSTOTAL_API_KEY` gesetzt |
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

## virustotal-scan {#virustotal-scan}

Lädt jedes `binary`-Artefakt vor der Veröffentlichung des Releases zu [VirusTotal](https://www.virustotal.com/) hoch
(Release-Workflows von Projekten mit einem Anwendungsmodul, das mit Go, Cargo, Gradle oder Maven gebaut wird). Der Step
hängt von den Build-Steps ab, und die Stage `publish` wartet auf ihn, daher stoppt ein fehlgeschlagener Scan das Release.
Binaries, die VirusTotal bereits kennt (gleicher SHA-256, z. B. bei einem erneuten Lauf), werden nicht noch einmal
hochgeladen; dann wird ihre letzte Analyse verwendet. Dateien über 32 MB werden über eine Upload-URL hochgeladen
(VirusTotal-Limit: 650 MB).

Der Scan schlägt fehl, wenn mehr Engines als `VIRUSTOTAL_MAX_MALICIOUS` ein Binary als `malicious` einstufen. Die
Engine-Zahlen ergeben das [Verdict](#malware-scan-reports): `malicious` über dem Schwellwert, `suspicious` bei jeder
anderen Detection, sonst `clean` (`unknown` ohne Ergebnis einer Engine). Die Ergebnisse werden als Malware-Scan-Report
`virustotal.malware-scan.json` gespeichert, mit einem Link zur aktuellen VirusTotal-Analyse pro Binary.

Hochgeladene Dateien werden mit den Partnern und Premium-Nutzern von VirusTotal geteilt. Nur für Binaries aktivieren, die
ohnehin veröffentlicht werden.

| Variable | Beschreibung |
| --- | --- |
| `VIRUSTOTAL_API_KEY` | API-Key (Secret); ohne ihn wird die Action übersprungen |
| `VIRUSTOTAL_MAX_MALICIOUS` | tolerierte Anzahl `malicious`-Ergebnisse pro Binary, Standard `2` |
| `VIRUSTOTAL_TIMEOUT` | Wartezeit auf alle Analysen (Go-Duration), Standard `20m` |

Die öffentliche API erlaubt 4 Anfragen pro Minute: Ergebnisse werden alle 30 Sekunden abgefragt, und Anfragen nach einem
Rate-Limit werden nach einer Minute wiederholt. Netzwerk: `www.virustotal.com`. Ausgabe: `report` / `malware-scan`.

### Malware-Scan-Reports {#malware-scan-reports}

Malware-Scanner speichern ihre Ergebnisse in einem scannerunabhängigen Format, `report` / `malware-scan`, als
`<scanner>.malware-scan.json` im Modul `root`. Konsumenten deklarieren diesen einen Input und erhalten alle Scanner;
[`changelog-generate`](./release.md#changelog-generate) rendert sie in die Release-Notes.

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

| Feld | Beschreibung |
| --- | --- |
| `name` | Release-Asset-Name des Binarys |
| `verdict` | `clean`, `suspicious`, `malicious` oder `unknown`, entschieden vom Scanner |
| `link` | Seite mit der aktuellen Analyse; leer bei Scannern ohne eine solche (z. B. lokale Scanner) |
| `stats` | Engine-Zahlen, nur bei Multi-Engine-Scannern |
| `detections` | `engine`, `category`, `result` jeder Engine, die die Datei gemeldet hat |

Die Release-Notes zeigen keine Detection-Zahlen, da sie sich mit der Zeit ändern und veralten würden. Ergebnisse mit
`link` verlinken auf die aktuelle Analyse; Ergebnisse ohne zeigen das Verdict, gekennzeichnet als Ergebnis zum
Release-Zeitpunkt:

```md
## Malware Scans

### VirusTotal

Links show the current analysis; results can change over time.

| File | SHA-256 | Result |
| --- | --- | --- |
| `linux_amd64` | `<sha256>` | [analysis](https://www.virustotal.com/gui/file/<sha256>) |
```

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
