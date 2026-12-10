# Architecture

This page is for developers who want to change CID. It explains how the code is split, how data flows from a
repository to a running CI job, and where each part lives. The user-facing view of the same model is in
[Pipeline model](../concepts/pipeline-model.md).

## Two halves, one binary

The `cid` binary contains two programs that share most of their code:

- **Runtime**: plans a pipeline for the repository in the current directory and runs its steps (`cid plan`,
  `cid action run`, `cid x`). This is what every generated CI job executes.
- **Generator (App)**: renders CI configuration for many repositories (`cid app-run`, `cid app-server`). For each
  repository it clones the code, runs the same planning code as the runtime, and writes the plan into the generated
  files.

The generator never runs actions, and the runtime never talks to the GitHub / GitLab API to change a repository. The
plan stored in the generated files is the contract between them:

```
                 generator (app-run / app-server)                       runtime (CI job)
repository ──► context ──► plan ──► render ──► .github/workflows/*   ──► cid plan execute --step <slug>
                                             .gitlab-ci.yml               ──► executor ──► action
                                             .cid/state-<provider>.json       └─► .dist/<slug>/
```

## From repository to plan

1. **Context** (`pkg/context`): `NewAppContext` (CLI) or `NewIsolatedAppContextFromDir` (App renders) collects
   everything planning needs: the merged configuration (`pkg/core/config`, embedded defaults plus `cid.yml`), the
   normalized environment ([normalizeci](../concepts/normalizeci.md), `pkg/common/api.GetCIDEnvironment`) and the
   modules ([repoanalyzer](../concepts/repoanalyzer.md)). The isolated variant ignores the process environment and
   `.env`, so concurrent renders in `app-server` don't see each other's values or the server's credentials.
2. **Catalog** (`pkg/builtin/builtincatalog`): builds the action list from `builtinaction.GetActions(nil)`, the
   workflow from `builtinworkflow.GetWorkflows()` and the executable candidates from the embedded `cid-index.json`.
   Action `Metadata()` is the only source of an action's rules, access and artifacts.
3. **Plan generation** (`pkg/core/plangenerate.GeneratePlan`): evaluates the [rules](../concepts/rules.md)
   (`pkg/core/rules`, CEL) per stage, action and module, creates one `Step` per match, resolves executables, collects
   network access and registry mirrors (`pkg/lib/registrymirror`), and wires dependencies by artifact type
   (`assignStepDependencies`).

The plan is plain data (`plangenerate.Plan`): steps with their action, module, environment, access, dependencies and
config. It can be printed (`cid plan generate`), stored in a state file or embedded in a pipeline.

## From plan to CI configuration

`pkg/app` holds the generator. The parts, in call order:

| Package | Responsibility |
| --- | --- |
| `appcmd` | `app-list`, `app-run`, `app-server` commands, platform selection from the environment |
| `appcore` | `ProcessRepository`: picks the platform task for a repository |
| `appgithub`, `appgitlab` | platform tasks (`GitHubWorkflowTask`, `GitLabWorkflowTask`) and the templates (`templates/wf-main.gohtml`) that render the CI files |
| `apptask` | shared task flow: clone, branch, render, commit and open / update the merge request (dry-run for the server); GitLab uses it directly, GitHub has its own copy of the flow |
| `appconfig` | workflow configs (main, release, pull request, nightly), runner tags, state file, plan persistence |
| `apptemplate` | the `install.sh` template |
| `appmergerequest` | auto-merge of the CID merge request |
| `appserver` | HTTP server for on-demand GitLab pipelines, S3 cache, request coalescing |

For every workflow type the task generates a plan with `CID_WORKFLOW_TYPE` set, and the platform renderer turns each
step into one job. Job dependencies come from the step's `RunAfter`, artifact downloads from `UsesOutputOf`. The plans
are written to `.cid/state-<provider>.json`; server renders embed them as `CID_PLAN_<WORKFLOW>` variables instead.
Platform details: [GitHub](../app/github.md), [GitLab](../app/gitlab.md), [GitLab server mode](../app/server-gitlab.md).

## From plan to a running step

A generated job calls `cid plan execute` with the stored plan and one `--step`. `pkg/cmd/plan.go` loads the plan
(`--state-file` / `--state-wf-name`, `--plan-env`, or a fresh plan when neither is given) and hands it to
`pkg/core/planexecute`:

1. `RunPlanStep` looks up the step's action in the catalog and builds its `ActionExecutionContext`
   (`pkg/common/api.GetActionContext`): the module, paths, and the environment filtered down to `NCI_*` plus the
   variables the action declares.
2. `RunAction` loads the step state from `.dist/<slug>/state.json`, records the action in the audit log and picks
   the executor for the action type (`pkg/core/actionexecutor`).
3. The executor runs the action:
   - `builtin`: calls the Go action with an `actionsdk.SDKClient` implementation (`actionexecutor/builtin`).
   - `container`: starts the REST API (`pkg/core/restapi`) on a socket for the step and runs the action image
     (`actionexecutor/containeraction`).
4. The action runs tools through the SDK (`ExecuteCommandV1`), which picks an [executable](../concepts/executables.md)
   candidate (host binary, container or Nix) and records it in the audit log. Outputs go through
   `ArtifactUploadV1` into `.dist/<slug>/`.
5. The state is written back to `.dist/<slug>/state.json` (`internal/state`), which later steps read to find their
   inputs, see [Artifacts and state](../concepts/artifacts.md).

With `--egress-filter audit|block`, `plan execute` doesn't run the steps itself: it starts the
[egress filter](../security/egress-filter.md) (`pkg/egress`) and re-executes itself as a child process inside it.

## Where things live

| Area | Location |
| --- | --- |
| CLI entrypoint / commands | `app.go`, `pkg/cmd` |
| Context (config, environment, modules) | `pkg/context`, `pkg/common/api`, `pkg/core/config` |
| Builtin actions / registry | `pkg/builtin/builtinaction`, `pkg/builtin/builtinaction/actions.go` |
| Builtin workflow | `pkg/builtin/builtinworkflow/workflow-main.go` |
| Catalog assembly, builtin executables | `pkg/builtin/builtincatalog`, `pkg/core/catalog` |
| Action SDK (interfaces, generated mocks) | `pkg/core/actionsdk` |
| Plan generation / execution | `pkg/core/plangenerate`, `pkg/core/planexecute` |
| Executors (builtin, container) | `pkg/core/actionexecutor` |
| REST API for container actions | `pkg/core/restapi` (`openapi.yaml`) |
| Rules | `pkg/core/rules` |
| Operator settings, registry mirrors | `pkg/core/settings`, `pkg/lib/registrymirror` |
| Provenance, SBOM, Sigstore, Maven repository client | `pkg/core/provenance`, `pkg/lib/sbom`, `pkg/lib/sigstore`, `pkg/lib/mavenrepo` |
| Workflow generator (GitHub / GitLab / server) | `pkg/app/*` |
| Egress filter | `pkg/egress` |
| Execution state | `internal/state` |
| Embedded default config | `pkg/core/config/files` |

## Design rules

These constraints shape most changes; breaking one usually shows up as a generated pipeline that differs from what
the code suggests.

- **The plan is fixed at render time.** Rules, network allow lists and permissions are decided when the generator
  runs and reviewed in the merge request. A job can't widen them at runtime.
- **Metadata is the contract.** Everything the generator needs about an action (rules, environment, network,
  permissions, artifacts) comes from `Metadata()`, which must work with a `nil` SDK.
- **Artifact types define the graph.** An `Input.Artifacts` entry creates a job dependency and an artifact download;
  stage order alone only matters for `publish` and `deploy`.
- **Step names are identifiers.** They become job keys, `.dist/` directories and state keys, so renaming an action
  changes every generated pipeline.
- **Renders are isolated.** The generator must not read the process environment, the working directory or
  `config.Current` for project data.
