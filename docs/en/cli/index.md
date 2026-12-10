# CLI Reference

```
cid [--log-level info] [--log-format color] [--log-caller] <command>
```

| Global flag | Default | Description |
| --- | --- | --- |
| `--log-level` | `info` | log level, e.g. `trace`, `debug`, `info`, `warn`, `error` |
| `--log-format` | `color` | log output format (see `cid --help` for the allowed values) |
| `--log-caller` | `false` | include the caller in log lines |

Commands that print tables accept `-f, --format` (the allowed formats are listed in the command's `--help`); some also
accept `-c, --columns`.

## Overview

| Command | Purpose |
| --- | --- |
| [`info`](#info) | print project information |
| [`module list`](#module) | list detected modules |
| [`stage list`](#stage) | list workflow stages |
| [`action list` / `action run`](#action) | list / run actions |
| [`plan generate` / `plan execute`](#plan) | generate / execute the pipeline plan |
| [`executables ...`](#executables) | manage tool candidates |
| [`catalog ...`](#catalog) | manage action / executable catalogs |
| [`x`](#x) | run any command in the project context |
| [`api`](#api) | serve the action REST API |
| [`app-list`, `app-run`, `app-server`](#vcs-app) | workflow generator |
| [`docs`](#docs) | generate Markdown for workflows and actions (legacy) |
| `version` | print the version |

## info

```bash
cid info [-e dep -e hostenv -e files -e plan]
```

Prints all project information (modules, environment, ...). `--exclude` / `-e` hides sections, default
`dep, hostenv, files`.

## module

```bash
cid module list [-f table]       # alias: cid m ls
```

Lists the modules found by repoanalyzer: name, directory, build system, ...

## stage

```bash
cid stage list [-w main] [-f table]     # alias: cid s ls
```

Lists the stages of all (or the given) workflows.

## action

```bash
cid action list [-f table]              # alias: cid a ls
cid action run <action> [-m <module>]   # alias: cid a r
```

`action run` runs one action (by name, e.g. `go-test`) for every module its rules match, limited with
`--module` / `-m` (repeatable). It does not run dependencies.

## plan

```bash
cid plan generate [--pin] [--config <file>]
cid plan execute [--stage <stage>] [--step <step>] [--state-file <file> --state-wf-name <wf> | --plan-env <var>]
                 [--config <file>] [--egress-filter off|audit|block] [--egress-allow <entry>]
                 [--egress-policy-file <file>] [--egress-report-file <file>]
```

`plan generate` prints the plan for the current repository as JSON. `--pin` pins exact executable versions.

`plan execute` runs the plan:

| Flag | Description |
| --- | --- |
| `-s, --stage` | only these stages (repeatable) |
| `--step` | only these steps, by id or slug (repeatable); dependencies are not run |
| `--state-file` | state file with stored plans (default `.cid/state.json`) |
| `--state-wf-name` | workflow key inside the state file; without it a fresh plan is generated |
| `--plan-env` | name of an env variable holding the plan as base64(gzip(json)) (self-contained GitLab pipelines); exclusive with `--state-wf-name` |
| `--config` | [operator config](../app/operator-config.md); only used when CID generates the plan itself |
| `--egress-filter` | run under the [egress filter](../security/egress-filter.md), default `$CID_EGRESS_FILTER` or `off` |
| `--egress-allow` | additional allowed endpoint in [short form](../security/egress-policy.md#short-form) (repeatable) |
| `--egress-policy-file` | additional [egress policy file](../security/egress-policy.md#policy-file) (repeatable) |
| `--egress-report-file` | JSON-lines file for requests outside the policy |

## executables

```bash
cid executables list [-f table] [-c columns]
cid executables update          # discover host / nix / container candidates into the lock file
cid executables clear           # remove the discovery cache
```

See [Executables](../concepts/executables.md).

## catalog

```bash
cid catalog list
cid catalog add <name> <url>
cid catalog update [<name>]
cid catalog remove <name>
cid catalog process -i <dir>    # preprocess a catalog directory (resolves image digests), e.g. the builtin catalog
```

A catalog (registry) provides additional actions, workflows and executables. Sources are stored in
`$XDG_CONFIG_HOME/cid/repositories.json`, the fetched data in `$XDG_CONFIG_HOME/cid/repo.d/<name>.json`.
The builtin catalog's `cid-index.json` is generated with `go run app.go catalog process -i pkg/builtin/builtincatalog/files`.

## x

```bash
cid x [-c <constraint>] [-e KEY=VALUE] [--types exec,container] [-p 8080] -- <command>
```

Runs a command with the CID environment and the selected [executable candidate](../concepts/executables.md), e.g.
`cid x -- go version` runs `go` from a container when it isn't installed locally.

## api

```bash
cid api --type http --listen localhost:7400 [--secret <key>]
cid api --type socket --socket cid.socket
```

Serves the action REST API for the current project, for developing container
actions. `--current-module <index>` selects the module the API reports as current.

## VCS app

These commands use the platform credentials from the environment (see [App](../app/index.md#platform-credentials)).

```bash
cid app-list [-f table]
cid app-run -c <channel>|all [-e <regex>] [--config <file>] [--egress-filter off|audit|block]
cid app-server [--config <file>] [--render-timeout 25s] [--max-concurrent-renders 10] [--repository-cache-ttl 60s]
               [--render-failure-ttl 60s] [--shutdown-timeout ...]
```

- `app-list`: repositories visible to the app with id, path, channel and remote.
- `app-run`: renders and pushes the CI configuration, see [App](../app/index.md).
- `app-server`: serves GitLab pipelines on demand, see [GitLab server mode](../app/server-gitlab.md).

## docs

```bash
cid docs -o <dir>
```

Writes Markdown pages for every workflow and action of the loaded catalogs. Legacy: the templates
(`pkg/docs/templates`) predate the current action metadata and don't render the configuration table. The
[action catalog](../actions/index.md) of this documentation is maintained by hand.
