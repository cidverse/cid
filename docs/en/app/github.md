# GitHub Actions

CID renders one workflow file per workflow type: `.github/workflows/cid-<workflow>.yml`.

## Workflow structure

- **Triggers** from the [workflow configuration](index.md#workflow-configuration): `workflow_dispatch` (with a
  `loglevel` input), `push` (branches / tags), `pull_request`, `schedule`.
- **Concurrency**: one run per workflow and ref; a new run cancels the one in progress.
- **Top-level permissions**: everything `none` except `actions: read` and `contents: read`.
- **One job per step**: job key = step slug, `needs` = the step's dependencies, optional `environment`.

Each job:

1. **Harden Runner** ([step-security/harden-runner](https://github.com/step-security/harden-runner)) with
   `egress-policy: block` and `allowed-endpoints` = the step's network access plus the GitHub allow list
   (GitHub, ghcr.io, keyserver, ...).
2. **Checkout** with full history and tags, `persist-credentials: false`.
3. **Prepare Tooling**: `.cid/scripts/install.sh` installs the pinned, verified CID release.
4. **Download Inputs > \<producer\>** for every step whose artifacts it consumes.
5. **Action**: `cid plan execute --state-file .cid/state-github.json --state-wf-name <wf> --step <slug>` with the
   step's environment (below).
6. **Upload Outputs**: `.dist/<slug>/` as artifact `<slug>-<run-id>`, retained for 1 day.

All third-party actions are pinned by commit hash.

## Job permissions

`GITHUB_TOKEN` scopes are computed per job:

| Scope | Level | When |
| --- | --- | --- |
| `actions`, `contents` | read | always |
| `id-token` | write | not on pull requests (provenance / keyless signing) |
| `contents` | write | action needs `releases` (not on pull requests) |
| `packages` | write | action needs `packages`, or a repository url variable points to GitHub Packages (`*.pkg.github.com`) (not on pull requests) |
| `security-events` | write | action needs `security-events` (SARIF upload; not on pull requests) |
| `attestations` | write | action needs `attestations` (not on pull requests) |
| `pages` | write | action needs `pages` (not on pull requests) |

Pull request runs never get write scopes.

## Environment of a job

`CID_WORKFLOW`, `CID_LOGLEVEL`, `GITHUB_TOKEN` and every variable the action declares, see
[Environment variables](../configuration/environment-variables.md#action-environment). Runner provided variables
(e.g. `GITHUB_WORKFLOW_REF`) are declared as pattern so they aren't overwritten.

## Environments

Steps are bound to GitHub environments (`environment: name:`), so environment secrets, protection rules and approvals
apply: main / release / nightly steps that use variables of the `main` / `release` / `nightly` environment, deploy steps of deployment
modules (environment named like the module's), and steps planned per environment matching the workflow's pattern
(`release-.*`, `pr-.*`, `nightly-.*`). Recommended setup: [Protected environments](../security/environments.md#github), repository settings:
[Securing a GitHub repository](../security/github.md).

Pages deployments (`github-pages-publish`) always run in the `github-pages` environment: the job uploads the site as
the `github-pages-<run attempt>` artifact and runs `actions/deploy-pages`. The repository needs Pages source **GitHub Actions** and a
tag rule `v*` on the `github-pages` environment, see [Static sites and Pages](../actions/static-sites.md#github-pages-publish).
