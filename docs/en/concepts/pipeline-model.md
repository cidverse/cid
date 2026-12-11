# Pipeline Model

CID builds a pipeline from four layers:

```
repository ──► modules ──► workflow (stages ──► actions) ──► plan (steps + dependencies) ──► CI jobs
```

## Modules

A **module** is one buildable unit of the repository, detected by
[repoanalyzer](https://github.com/cidverse/repoanalyzer) from the files in it (`go.mod`, `build.gradle(.kts)`,
`pom.xml`, `package.json`, `Cargo.toml`, `pyproject.toml`, `*.csproj`, `Chart.yaml`, ...). A repository can contain
several modules, also of different build systems. `cid module list` shows them; details in
[Module detection](repoanalyzer.md).

Each module has:

| Property | Example | Rule variable |
| --- | --- | --- |
| Name / slug | `cid` | `MODULE_NAME`, `MODULE_SLUG` |
| Build system | `gomod`, `gradle`, `maven`, `npm`, `cargo`, `dotnet`, `pyproject-poetry`, `pyproject-uv`, `helm`, `ansible`, `rspress` | `MODULE_BUILD_SYSTEM` |
| Build system syntax | `groovy`, `kotlin` (gradle) | `MODULE_BUILD_SYSTEM_SYNTAX` |
| Role | `site` (static site / docs), `library`, `application`, `test` (unclassified modules are `application`) | `MODULE_ROLE` |
| Config / specification type | `renovate`, `github-workflow`, `openapi`, ... | `MODULE_CONFIG_TYPE`, `MODULE_SPECIFICATION_TYPE` |
| Deployment type / spec | `helm`, `helmfile` | `MODULE_DEPLOYMENT_TYPE`, `MODULE_DEPLOYMENT_SPEC` |
| Files | relative paths in the module | `MODULE_FILES` |
| Submodules | nested build files (e.g. gradle subprojects) | – |

## Workflows and stages

A **workflow** is an ordered list of **stages**, each a list of **actions**. Stages and actions can carry
[rules](rules.md); an action is only planned when the stage rules, the workflow action rules and the action's own
metadata rules all match.

CID ships one builtin workflow, [`main`](../workflows/main.md), with the stages:

`build` → `test` → `lint` → `package` → `scan` → `publish` → `deploy`

The generator renders the same workflow several times with a different **workflow type** (`main`, `release`,
`pull-request`, `nightly`), exposed to rules as `CID_WORKFLOW_TYPE`.

## Actions

An **action** is one task, e.g. `go-build` or `trivyfs-scan`. Its metadata declares:

| Field | Meaning |
| --- | --- |
| `name`, `description`, `category` | identity and catalog grouping |
| `scope` | `project` (one step per project) or `module` (one step per matching module) |
| `rules` | CEL rules that select where the action applies |
| `runIfChanged` | path globs; GitLab merge request pipelines only run the job if they changed |
| `access.env` | environment variables the action may read (secret, required, pattern, network url) |
| `access.executables` | tools and version constraints the action needs |
| `access.network` | hosts the action may reach (allow lists, registry mirrors) |
| `access.resources` | platform permissions: `releases`, `packages`, `security-events`, `attestations`, `pages` |
| `access.idTokens` | OIDC ID tokens the job must provide (e.g. Sigstore) |
| `input.artifacts` / `output.artifacts` | artifact types consumed / produced, they define the step graph |

Action types:

- `builtin`: implemented in Go inside CID, see the [catalog](../actions/index.md).
- `container`: runs in a container image and talks to CID through a REST API.
- `githubaction`: reserved, not implemented.

## Plan

Plan generation turns the workflow into a **plan**, a flat list of **steps**:

1. Select the workflow and the actions whose stage and workflow rules match.
2. For each action, create one step per project (`project` scope) or per matching module (`module` scope).
3. If the rules don't match with the project variables, evaluate them again per **deployment environment** (GitHub /
   GitLab environments and their variables). Every match becomes a step bound to that environment, e.g.
   `helm-deploy` once per environment that defines `DEPLOYMENT_*` variables.
4. Resolve executable constraints against the known candidates; with `--pin` the exact versions are written into the
   plan.
5. Add network access: action hosts, module repository hosts, hosts of `NetworkURL` variables, registry
   [mirrors](../app/operator-config.md).
6. Wire dependencies (below) and sort the steps topologically.

### Dependencies

Steps are connected by **artifact type**, not by stage order:

- A step that declares an `input.artifacts` type depends on every step whose `output.artifacts` produces that type
  (`RunAfter`, CI `needs`) and downloads its outputs (`UsesOutputOf`, CI artifact download).
- `publish` and `deploy` steps additionally depend on every step of an earlier stage.
- A step is never its own producer, so an action can consume and produce the same type (e.g. `sbom-merge`).

Everything else runs in parallel as far as the CI system allows.

### Step identity

Step names include the module and environment, e.g. `go-build-cid` or `helm-deploy-app-production`. The slug of the
name is the job key and the `.dist/<slug>/` directory. Renaming an action therefore changes job names and state keys.

### Storage

| Where | Format |
| --- | --- |
| `cid plan generate` | JSON on stdout |
| `.cid/state-github.json`, `.cid/state-gitlab.json` | rendered by the [App](../app/index.md), one plan per workflow |
| `CID_PLAN_<WORKFLOW>` | base64(gzip(JSON)), embedded in server-rendered GitLab pipelines |

## Execution

`cid plan execute` runs the selected steps in topological order. For each step it:

1. Builds the action context: module, filtered environment (`NCI_*` + declared `access.env`), artifacts of the input
   steps, configured mirrors.
2. Runs the action with the matching executor (builtin or container).
3. Stores outputs and the step state in `.dist/<step-slug>/` (see [Artifacts](artifacts.md)).

Filters: `--stage`, `--step` (by id or slug). `--step` does not run dependencies; in CI the job graph does that.
