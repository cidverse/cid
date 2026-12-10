# Running CID Locally

Most projects never call `cid` directly: the [App](../app/index.md) generates the pipelines and every job runs
`cid` itself. Use the CLI to see what CID would do for a repository, to debug a step on your machine or to
develop actions.

## Install

CID is a single static binary. Releases are published on GitHub
(`https://github.com/cidverse/cid/releases`) with a SHA-256 checksum and a GPG signature (`linux_amd64`,
`linux_amd64.sha256`, `linux_amd64.asc`).

From source:

```bash
go install github.com/cidverse/cid@latest
```

Generated pipelines install CID themselves with `.cid/scripts/install.sh <version> <sha256> <gpg-fingerprint>`, which
verifies the checksum and the signature before installing the binary. To download releases from a mirror instead of
GitHub, configure a [`cid` mirror](../app/operator-config.md#registry-mirrors) in the operator config.

## Requirements

- A git repository: CID reads branch, tag and commit information from git and from the CI system (see
  [CI normalization](../concepts/normalizeci.md#variables)).
- The tools of the actions you run, either on the `PATH` or through a container runtime (`docker` / `podman`). See
  [Executables](../concepts/executables.md).

## First steps

Run these in the root of a repository:

```bash
cid info                    # project information: modules, env, ... (see `cid info --help` for exclusions)
cid module list             # detected modules and their build systems
cid action list             # every action in the catalog
cid plan generate           # the plan cid would run, as JSON
cid plan execute            # run the whole plan
```

Run only part of the plan:

```bash
cid plan execute --stage build                 # one stage
cid plan execute --step go-build-cid           # one step, by id or slug (dependencies are NOT run first)
cid action run go-test                         # one action, for every matching module
cid action run go-test -m cid                  # one action, limited to a module
```

Run any command in the project context (tool picked from the configured executables, e.g. a container):

```bash
cid x -- go version
cid x -c ">= 1.22.0" -- go version
```

## Local vs. CI

Locally, the workflow type (`CID_WORKFLOW_TYPE`) is empty. Rules that require a specific workflow type therefore don't
match: release-only steps (SBOMs, signing, release publishing), the `publish` stage and the `deploy` stage are not
planned. The `lint` stage runs (its rule is `CID_WORKFLOW_TYPE != "release"`).

In CI, generated jobs run a plan that was stored when the pipeline was rendered:

```bash
cid plan execute --state-file .cid/state-github.json --state-wf-name main --step <slug>
```

Without `--state-file` / `--state-wf-name` / `--plan-env`, `plan execute` generates a fresh plan from the current code
and repository state, which is useful to test changes to actions locally.

## Reproducing a CI job

To debug a failing job, run the plan the job ran instead of a fresh one:

1. Check out the commit of the failing pipeline. The committed `.cid/state-<provider>.json` contains the plan of every
   workflow.
2. Copy the `cid plan execute` command from the job log (GitHub: the `Action - <step>` step) and run it with a higher
   log level:

   ```bash
   cid --log-level debug plan execute --state-file .cid/state-github.json --state-wf-name release --step <slug>
   ```

   The workflow keys are `main`, `release`, `pull-request` and `nightly`.
3. If the step consumes artifacts of earlier steps, run those first: `--step` is repeatable, and the selected steps
   run in dependency order. Outputs land in `.dist/<step-slug>/` as in CI.
4. Set the variables the action declares (tokens, repository URLs) in the shell or in a `.env` file; locally nothing
   provides them. The action's page in the [catalog](../actions/index.md) lists them.

Server-rendered GitLab pipelines have no committed state file. Fetch it from the server
(`/v1/gitlab/<project_id>/<source>/<ref>/state-gitlab.json`, see [Endpoints](../app/server-gitlab.md#endpoints)) and
pass it as `--state-file`.

## Next steps

- [CLI reference](index.md): all commands and flags
- [Pipeline model](../concepts/pipeline-model.md): how a plan is built
- [Action catalog](../actions/index.md): what runs for your build system
