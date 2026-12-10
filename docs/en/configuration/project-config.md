# Project Configuration (`cid.yml`)

A repository can contain a `cid.yml` in its root. It is merged over the embedded defaults
(`pkg/core/config/files/cid-main.yaml`, `cid-tools.yaml`). Values can also be overridden by environment variables with
the `CID_` prefix (configor).

```yaml
# tool version constraints for `cid x`
dependencies:
  go: ">= 1.22.0"

# project conventions
conventions:
  branching: GitFlow
  commit: ConventionalCommits

# environment for every action (lowest priority, see below)
env:
  SOME_SETTING: value
  SOME_SECRET: ENC[pgp:...]

# allowed executable candidate types
command-execution-types:
  - exec
  - container
  - nix-store

# additional host tools
localtools:
  - binary: ["docker"]
    lookup:
      - key: PATH
        version: 0.0.0
```

## Keys

| Key | Default | Description |
| --- | --- | --- |
| `dependencies` | `{}` | version constraints per tool, used by `cid x` when selecting an executable |
| `conventions.branching` | `GitFlow` | branching model, exposed as `CID_CONVENTION_BRANCHING` |
| `conventions.commit` | `ConventionalCommits` | commit convention, exposed as `CID_CONVENTION_COMMIT` |
| `env` | `{}` | environment variables for actions |
| `command-execution-types` | `exec`, `container`, `nix-store` | which [candidate types](../concepts/executables.md) may run tools |
| `localtools` | `docker`, `podman` | `PATH` discovery rules for host executables |
| `catalog_sources`, `registry` | – | internal: loaded catalogs (set by CID) |

## What `cid.yml` can't do

- Projects can't change the workflow (stages, actions) or the generated CI configuration through `cid.yml`. The
  generator reads project **CI/CD variables** for its settings (e.g. `CID_RUNNER_TAGS`, `CID_AUTO_MERGE_AFTER`,
  `CID_EGRESS_FILTER`), see [Environment variables](environment-variables.md#generator-settings).
- Settings that projects must not override (registry mirrors) live in the
  [operator configuration](../app/operator-config.md).

## Environment priority

For a local or CI run, the action environment is built from (highest first):

1. process environment (excluding shell internals such as `PATH`, `HOME`, `PWD`),
2. `.env` in the working directory,
3. `env:` from `cid.yml`,
4. normalized CI variables (`NCI_*`) and `CID_CONVENTION_*`.

App renders (`app-run`, `app-server`) ignore the process environment and `.env`, so server credentials never leak into
a project's rules.
