# CLI-Referenz

```
cid [--log-level info] [--log-format color] [--log-caller] <command>
```

| Globales Flag | Standard | Beschreibung |
| --- | --- | --- |
| `--log-level` | `info` | Log-Level, z. B. `trace`, `debug`, `info`, `warn`, `error` |
| `--log-format` | `color` | Ausgabeformat der Logs (erlaubte Werte siehe `cid --help`) |
| `--log-caller` | `false` | Aufrufer in Log-Zeilen ausgeben |

Befehle, die Tabellen ausgeben, akzeptieren `-f, --format` (die erlaubten Formate stehen in der `--help` des Befehls);
einige akzeptieren außerdem `-c, --columns`.

## Überblick {#overview}

| Befehl | Zweck |
| --- | --- |
| [`info`](#info) | Projektinformationen ausgeben |
| [`module list`](#module) | erkannte Module auflisten |
| [`stage list`](#stage) | Workflow-Stages auflisten |
| [`action list` / `action run`](#action) | Actions auflisten / ausführen |
| [`plan generate` / `plan execute`](#plan) | Pipeline-Plan erzeugen / ausführen |
| [`executables ...`](#executables) | Tool-Kandidaten verwalten |
| [`catalog ...`](#catalog) | Action- / Executable-Kataloge verwalten |
| [`x`](#x) | beliebigen Befehl im Projektkontext ausführen |
| [`api`](#api) | die Action-REST-API bereitstellen |
| [`app-list`, `app-run`, `app-server`](#vcs-app) | Workflow-Generator |
| [`docs`](#docs) | Markdown für Workflows und Actions erzeugen (Legacy) |
| `version` | Version ausgeben |

## info {#info}

```bash
cid info [-e dep -e hostenv -e files -e plan]
```

Gibt alle Projektinformationen aus (Module, Umgebung, ...). `--exclude` / `-e` blendet Abschnitte aus, Standard
`dep, hostenv, files`.

## module {#module}

```bash
cid module list [-f table]       # alias: cid m ls
```

Listet die von repoanalyzer gefundenen Module: Name, Verzeichnis, Build-System, ...

## stage {#stage}

```bash
cid stage list [-w main] [-f table]     # alias: cid s ls
```

Listet die Stages aller (oder der angegebenen) Workflows.

## action {#action}

```bash
cid action list [-f table]              # alias: cid a ls
cid action run <action> [-m <module>]   # alias: cid a r
```

`action run` führt eine Action (per Name, z. B. `go-test`) für jedes Modul aus, auf das ihre Regeln zutreffen,
eingeschränkt mit `--module` / `-m` (mehrfach verwendbar). Abhängigkeiten werden nicht ausgeführt.

## plan {#plan}

```bash
cid plan generate [--pin] [--config <file>]
cid plan execute [--stage <stage>] [--step <step>] [--state-file <file> --state-wf-name <wf> | --plan-env <var>]
                 [--config <file>] [--egress-filter off|audit|block] [--egress-allow <entry>]
                 [--egress-policy-file <file>] [--egress-report-file <file>]
```

`plan generate` gibt den Plan für das aktuelle Repository als JSON aus. `--pin` fixiert exakte Executable-Versionen.

`plan execute` führt den Plan aus:

| Flag | Beschreibung |
| --- | --- |
| `-s, --stage` | nur diese Stages (mehrfach verwendbar) |
| `--step` | nur diese Steps, per ID oder Slug (mehrfach verwendbar); Abhängigkeiten werden nicht ausgeführt |
| `--state-file` | State-Datei mit gespeicherten Plänen (Standard `.cid/state.json`) |
| `--state-wf-name` | Workflow-Key in der State-Datei; ohne ihn wird ein neuer Plan erzeugt |
| `--plan-env` | Name einer Umgebungsvariablen, die den Plan als base64(gzip(json)) enthält (eigenständige GitLab-Pipelines); schließt `--state-wf-name` aus |
| `--config` | [App-Konfiguration](../app/operator-config.md); nur verwendet, wenn CID den Plan selbst erzeugt |
| `--egress-filter` | unter dem [Egress-Filter](../security/egress-filter.md) ausführen, Standard `$CID_EGRESS_FILTER` oder `off` |
| `--egress-allow` | zusätzlicher erlaubter Endpunkt in [Kurzform](../security/egress-policy.md#short-form) (mehrfach verwendbar) |
| `--egress-policy-file` | zusätzliche [Egress-Policy-Datei](../security/egress-policy.md#policy-file) (mehrfach verwendbar) |
| `--egress-report-file` | JSON-Lines-Datei für Anfragen außerhalb der Policy |

## executables {#executables}

```bash
cid executables list [-f table] [-c columns]
cid executables update          # discover host / nix / container candidates into the lock file
cid executables clear           # remove the discovery cache
```

Siehe [Executables](../concepts/executables.md).

## catalog {#catalog}

```bash
cid catalog list
cid catalog add <name> <url>
cid catalog update [<name>]
cid catalog remove <name>
cid catalog process -i <dir>    # preprocess a catalog directory (resolves image digests), e.g. the builtin catalog
```

Ein Katalog (Registry) stellt zusätzliche Actions, Workflows und Executables bereit. Quellen werden in
`$XDG_CONFIG_HOME/cid/repositories.json` gespeichert, die abgerufenen Daten in
`$XDG_CONFIG_HOME/cid/repo.d/<name>.json`. Die `cid-index.json` des eingebauten Katalogs wird mit
`go run app.go catalog process -i pkg/builtin/builtincatalog/files` erzeugt.

## x {#x}

```bash
cid x [-c <constraint>] [-e KEY=VALUE] [--types exec,container] [-p 8080] -- <command>
```

Führt einen Befehl mit der CID-Umgebung und dem gewählten [Executable-Kandidaten](../concepts/executables.md) aus,
z. B. führt `cid x -- go version` `go` aus einem Container aus, wenn es lokal nicht installiert ist.

## api {#api}

```bash
cid api --type http --listen localhost:7400 [--secret <key>]
cid api --type socket --socket cid.socket
```

Stellt die Action-REST-API für das aktuelle Projekt bereit, zum Entwickeln von Container-Actions.
`--current-module <index>` wählt das Modul, das die API als aktuelles meldet.

## VCS-App {#vcs-app}

Diese Befehle nutzen die Plattform-Zugangsdaten aus der Umgebung (siehe [App](../app/index.md#platform-credentials)).

```bash
cid app-list [-f table]
cid app-run -c <channel>|all [-e <regex>] [--config <file>] [--egress-filter off|audit|block]
cid app-server [--config <file>] [--render-timeout 25s] [--max-concurrent-renders 10] [--repository-cache-ttl 60s]
               [--render-failure-ttl 60s] [--shutdown-timeout ...]
```

- `app-list`: für die App sichtbare Repositorys mit ID, Pfad, Kanal und Remote.
- `app-run`: rendert und pusht die CI-Konfiguration, siehe [App](../app/index.md).
- `app-server`: liefert GitLab-Pipelines bei Bedarf aus, siehe [GitLab-Server-Modus](../app/server-gitlab.md).

## docs {#docs}

```bash
cid docs -o <dir>
```

Schreibt Markdown-Seiten für jeden Workflow und jede Action der geladenen Kataloge. Legacy: Die Templates
(`pkg/docs/templates`) sind älter als die aktuellen Action-Metadaten und rendern die Konfigurationstabelle nicht. Der
[Action-Katalog](../actions/index.md) dieser Dokumentation wird von Hand gepflegt.
