# Überblick

CID erzeugt und führt CI/CD-Pipelines aus. Es erkennt die Module eines Repositorys (Go, Java, .NET, Python, Node, Rust,
Helm, Ansible, ...) und plant eine Pipeline dafür: Build, Test, Lint, Scan, SBOMs, Signierung, Release und Deployment.
Die CID GitHub / GitLab App rendert diese Pipeline als GitHub-Actions- / GitLab-CI-Konfiguration und hält sie über
Merge Requests aktuell, sodass Projekte keine Pipeline-Dateien pflegen müssen. Jeder erzeugte Job führt die `cid`-CLI
aus, die dieselben Schritte auch auf einem Entwicklerrechner ausführt.

## Funktionen {#capabilities}

| Bereich | Was CID macht | Doku |
| --- | --- | --- |
| Pipeline-Planung | Erkennt Module, wählt Actions über CEL-Regeln aus, verbindet Steps anhand der Artefakttypen zu einem DAG | [Pipeline-Modell](concepts/pipeline-model.md), [Regeln](concepts/rules.md) |
| Lokale / CI-Laufzeit | Führt einen Step, eine Stage oder den ganzen Plan mit demselben Befehl lokal und in CI aus | [CLI-Referenz](cli/index.md), [CID lokal ausführen](cli/local.md) |
| Eingebaute Actions | Build-, Test-, Lint-, Scan-, SBOM-, Signier-, Publish- und Deploy-Actions für gängige Ökosysteme | [Action-Katalog](actions/index.md) |
| Standard-Workflow | Ein `main`-Workflow, spezialisiert je Workflow-Typ (main, release, pull request, nightly) | [Main-Workflow](workflows/main.md) |
| Tool-Ausführung | Nutzt lokale Binaries, Container oder Nix, ausgewählt über Versions-Constraints | [Executables](concepts/executables.md) |
| Artefakte und State | Legt Ergebnisse mit einer State-Datei in `.dist/<step>/` ab und reicht sie zwischen CI-Jobs weiter | [Artefakte](concepts/artifacts.md) |
| Supply Chain | Checksummen, GPG- und schlüssellose Sigstore-Signierung, SLSA-Provenance, zusammengeführte SBOMs | [Supply Chain](supply-chain/index.md) |
| Workflow-Generator | Rendert GitHub-Actions- / GitLab-CI-Pipelines für viele Repositorys und hält sie über Merge Requests aktuell | [App](app/index.md) |
| Server-Modus | Liefert GitLab-Pipelines bei Bedarf über `include:remote` aus, ohne committete CI-Dateien | [GitLab-Server-Modus](app/server-gitlab.md) |
| Netzwerk-Härtung | Netzwerk-Allowlists pro Step (harden-runner, eingebauter Egress-Filter), Tokens mit minimalen Rechten | [Sicherheit](security/index.md) |
| Registry-Mirrors | Ersetzt Upstream-Paket-Registries durch Mirrors des Betreibers, in Allowlists und Tool-Konfigurationen | [App-Konfiguration](app/operator-config.md) |

## Wo anfangen {#where-to-start}

| Du möchtest | Lies |
| --- | --- |
| CID in deinen Repositorys nutzen (verwaltete App auf github.com / gitlab.com, Konfiguration, Releases, Deployments) | [Erste Schritte](getting-started/index.md) |
| CID auf deinem Rechner an einem Repository ausprobieren, einen Step debuggen | [CID lokal ausführen](cli/local.md) |
| eine eigene App- oder Server-Instanz betreiben | [Self-Hosted App](app/index.md), [App-Konfiguration](app/operator-config.md) |
| verstehen, wie eine Pipeline aufgebaut wird | [Pipeline-Modell](concepts/pipeline-model.md), [Main-Workflow](workflows/main.md) |
| einen Befehl, eine Action, eine Variable oder ein Dateiformat nachschlagen | [CLI](cli/index.md), [Action-Katalog](actions/index.md), [Konfiguration](configuration/index.md) |
| CID selbst ändern | [Entwicklung](development/index.md) |
