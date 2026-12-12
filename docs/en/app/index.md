# Self-Hosted Workflow Generator (App)

This section is for operators who run their own instance of the App, e.g. for GitHub Enterprise, self-managed GitLab
or with their own registry mirrors and runners. On github.com and gitlab.com you can use the managed App instead, see
[Getting started](../getting-started/index.md#choose-a-setup).

The CID GitHub / GitLab App is CID itself. It renders the CI configuration of many repositories from the
[main workflow](../workflows/main.md) and keeps it up to date through pull / merge requests. Projects never edit the
generated files; changes come from new CID versions, action metadata and CI/CD variables.

| Mode | Command | Result |
| --- | --- | --- |
| Batch | `cid app-run` | commits the rendered files to a branch and opens / updates a PR / MR per repository |
| On demand (GitLab) | `cid app-server` | serves the pipeline through `include:remote`, nothing is committed, see [GitLab server mode](server-gitlab.md) |
| Inspect | `cid app-list` | lists the repositories the credentials can see, with channel |

| Page | Content |
| --- | --- |
| [Operator configuration](operator-config.md) | `--config` file: registry mirrors |
| [GitHub](github.md), [GitLab](gitlab.md) | what the generated pipelines look like |
| [GitLab server mode](server-gitlab.md) | running `cid app-server` |

Settings from the environment (runner tags, auto-merge, egress filter) are listed in
[Generator settings](../configuration/environment-variables.md#generator-settings).

## Platform credentials

Selected from the environment, one of:

| Platform | Variables |
| --- | --- |
| GitHub App | `GITHUB_APP_ID` + `GITHUB_APP_PRIVATE_KEY_FILE` (path to the app's private key) |
| GitHub user | `GITHUB_USERNAME` + `GITHUB_TOKEN` |
| GitLab | `GITLAB_SERVER` + `GITLAB_ACCESS_TOKEN` |

## Generated files

| Platform | Files |
| --- | --- |
| GitHub | `.github/workflows/cid-<workflow>.yml` per workflow (`cid-main.yml`, `cid-release.yml`, `cid-pull-request.yml`, `cid-nightly.yml`), `.cid/state-github.json`, `.cid/scripts/install.sh` |
| GitLab | `.gitlab-ci.yml` (all workflows in one file), `.cid/state-gitlab.json`, `.cid/scripts/install.sh` |

The state file contains, per workflow, the [plan](../concepts/pipeline-model.md#plan) generated at render time (steps,
access, dependencies) and the global network allow list. Every job runs
`cid plan execute --state-file .cid/state-<provider>.json --state-wf-name <workflow> --step <slug>`, so what a job does
is fixed when the pipeline is rendered and reviewed in the MR.

`.cid/scripts/install.sh <version> <sha256> <gpg-fingerprint>` downloads the pinned CID release, verifies its SHA-256
and GPG signature, and installs it (GitHub: into the runner tool cache).

## `cid app-run`

```bash
cid app-run -c all                       # every repository
cid app-run -c production -e '^my-group/' # by channel and <namespace>/<name> regex
cid app-run -c all --config operator.yaml --egress-filter audit
```

For each selected repository:

1. Clone into a temp directory and create branch `ci/cid-workflow-<cid-version>`.
2. Load the project's CI/CD variables and deployment environments; detect modules.
3. Generate one plan per workflow type and render the files.
4. If there are changes: optionally [auto-merge](#auto-merge) the previous MR, otherwise commit, force-push and
   create / update the MR (id `cid-workflow-<hash>`, so reruns update the same MR).

Repositories are skipped when their channel or `--expr` regex doesn't match. The default empty channel matches
nothing, pass `-c all` to process every repository.

### Channels

Repositories opt into early versions with topics:

| Channel | Condition |
| --- | --- |
| `alpha` | topic `cid-wf-alpha` in an allow-listed namespace |
| `beta` | topic `cid-wf-beta` |
| `production` | default |

### Auto-merge

With `CID_AUTO_MERGE_AFTER` (e.g. `24h`, `1d`; `0` disables) in the `app-run` environment or as project variable,
CID merges its own open MR of the current version's branch before pushing, if:

- the MR is older than the delay (since creation) and not a draft,
- it is mergeable,
- every changed file equals a fresh render at the MR's head commit.

A merge skips the push. The order matters: every push restarts the MR pipeline, so merging first lets MRs age.

## Workflow configuration

The App renders one CI workflow per [workflow type](../workflows/main.md#workflow-types) (main, release, pull
request, nightly).

Defaults: job timeout 20 minutes, egress policy `block` (GitHub: harden-runner, GitLab: builtin egress filter), container runtime `podman` (GitLab).
Changes to these files don't trigger workflows: `README.md`, `LICENSE`, `.gitignore`, `.gitattributes`,
`.editorconfig`, `renovate.json`, `CODEOWNERS`, `SECURITY.md` (GitHub `paths-ignore`).

Platform specifics: [GitHub](github.md), [GitLab](gitlab.md).

## Rendering is isolated

Each repository is rendered with its own configuration. The App's own environment and `.env` are ignored, so
concurrent renders don't interfere and App credentials never reach a project's rules.
