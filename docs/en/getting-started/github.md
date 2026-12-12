# Getting Started on github.com

This guide sets up a repository on github.com with the managed CID App, from installing the App to the first release,
including the recommended security settings. Each step links to the reference page with the details. For what CID runs
and how to configure it, see the [overview](index.md).

## Prepare the Actions settings

Settings → Actions → General. Do this first, so the CID workflows can run on the first pull request:

| Setting | Value |
| --- | --- |
| Actions permissions | *Allow selected actions and reusable workflows*: actions created by GitHub and `step-security/harden-runner@*` |
| Require actions to be pinned to a full-length commit SHA | on |
| Fork pull request workflows | *Require approval for all external contributors* |
| Workflow permissions | *Read repository contents and packages permissions* |
| Allow GitHub Actions to create and approve pull requests | off |

**Require actions to be pinned to a full-length commit SHA** (a checkbox below the allowed actions) makes GitHub reject
every `uses:` that references a tag or branch. A tag can be moved to malicious code at any time, as in the
`tj-actions/changed-files` compromise; a commit SHA can't. It also covers workflows written by hand next to CID's.

CID pins every action by commit hash and grants write scopes per job, so these settings don't limit it. In an
organization, set them once in the organization settings. Details:
[Actions settings](../security/github.md#actions-settings).

## Install the App

Install the [CID workflow generator](https://github.com/apps/cid-workflow) GitHub App on your account or organization,
for all repositories or only selected ones.

To stop, uninstall the App or remove the repository from its selection; the generated files stay until you delete them.

## Review and merge the pull request

CID opens a pull request from the branch `ci/cid-workflow-<cid-version>` with `.github/workflows/cid-*.yml`,
`.cid/state-github.json` and `.cid/scripts/install.sh`. Review it like any other change: the state file lists every
step with its tools, variables, network access and permissions. Then merge it.

Later CID versions and repository changes arrive as new or updated pull requests, see
[The CID pull / merge request](index.md#the-cid-pull--merge-request).

## Secure the repository

Release secrets and the right to publish a release are what an attacker wants. The following settings make sure only
reviewed code reaches the default branch, only release managers can start a release and only release jobs can read
release secrets. Use **rulesets** throughout; in an organization, define them once for all repositories.

The branch and tag rulesets below can be imported instead of configured by hand: download the file, then Settings →
Rules → Rulesets → New ruleset → **Import a ruleset**. In the organization settings (Repository → Rulesets) the import
works the same; choose the target repositories afterwards.

### Branch ruleset

Settings → Rules → Rulesets → New ruleset → **New branch ruleset**, target *Include default branch*, or import
<a href="/rulesets/github-branch-ruleset.json" download>github-branch-ruleset.json</a>:

- **Restrict deletions**, **Block force pushes**, **Require linear history**
- **Require a pull request before merging** with at least one approval, *Dismiss stale pull request approvals*,
  *Require review from Code Owners* and *Require approval of the most recent reviewable push*
- A `CODEOWNERS` entry for `/.github/` and `/.cid/`, so workflow changes need an owner's approval
- **Require status checks to pass**: the jobs of the CID pull request workflow. They can only be selected after they
  ran once, so add them after the first pull request (not part of the import file, the job names depend on the
  repository).

Leave the bypass list empty. With only one maintainer, nobody can approve your pull requests: import
<a href="/rulesets/github-branch-ruleset-single-maintainer.json" download>github-branch-ruleset-single-maintainer.json</a> instead, which lets the *Admin* role merge pull requests without approval (direct pushes
stay blocked). Add the CID App (*For pull requests only*) only if CID should
[auto-merge](../app/index.md#auto-merge) its pull requests. Details: [Branch ruleset](../security/github.md#branch-ruleset).

### Tag rulesets

The bypass list applies to all rules of a ruleset, so release tags need two: Settings → Rules → Rulesets → New ruleset →
**New tag ruleset**, both targeting the tags `v*`.

| Ruleset | Rules | Bypass list | Import |
| --- | --- | --- | --- |
| Protection | **Restrict updates**, **Restrict deletions**, **Block force pushes** | empty | <a href="/rulesets/github-tag-protection-ruleset.json" download>github-tag-protection-ruleset.json</a> |
| Creation | **Restrict creations** | *Maintain* and *Admin* roles (or a release team) | <a href="/rulesets/github-tag-creation-ruleset.json" download>github-tag-creation-ruleset.json</a> |

A pushed `v*` tag starts the release workflow, so without these rulesets anyone with write access can publish a release.
A published release tag can't be moved or deleted by anyone; to fix a broken release, publish a new version. Details:
[Tag rulesets](../security/github.md#tag-rulesets).

### Release environment

Settings → Environments → **New environment** `release`:

1. **Deployment branches and tags**: *Selected branches and tags*, add the tag rule `v*`.
2. **Environment secrets**: add the release secrets, e.g. `GPG_PRIVATE_KEY`, `GPG_PASSPHRASE`, `MAVEN_*`, registry
   and publishing tokens.
3. Delete the repository and organization copies of these secrets: they stay readable by every workflow on every branch.
4. Optionally add **required reviewers** to approve every release.

CID only binds release steps to `release` if the environment exists and the step uses one of its variables, so create it
before the next render. Create `main` / `nightly` environments the same way (deployment branch: the default branch) if
main or nightly steps need secrets (e.g. snapshot publishing), and one environment per deployment target (`staging`, `production`, ...).

Secrets that the pull request workflow needs, e.g. `SONAR_TOKEN`, stay at repository level. Details:
[Protected environments](../security/environments.md#github).

### General settings

Settings → General:

- **Commits → Allow comments on individual commits**: off. Discussions belong in pull requests, where they are
  reviewed and must be resolved.
- **Releases → Enable release immutability**: on. A published release then can't get new or changed assets and its
  tag can't be moved. CID publishes releases as a draft first, so it works with this setting.

Details: [General settings](../security/github.md#general-settings).

### Advanced Security

Settings → Advanced Security:

- **Private vulnerability reporting**: on
- **Dependency graph**, **Dependabot alerts**: on
- **Secret Protection**: on, then **Push protection** (shown below it once Secret Protection is on): on
- **Code scanning**: CID uploads the SARIF reports of its scanners; set the check run failure thresholds to *High or
  higher* (security) and *Only errors* (standard)

Details: [Advanced Security](../security/github.md#advanced-security).

### Organization

If the repository belongs to an organization: require two-factor authentication or SSO, set the member base permission
to *Read*, allow only fine-grained tokens with an expiry, and don't store release secrets as organization secrets.
Details: [Organization](../security/github.md#organization).

## Optional actions

Most optional actions are enabled by a secret or variable, e.g. `SONAR_TOKEN` for SonarQube or `MAVEN_REPO_URL` for
package publishing, see [Enabling optional actions](index.md#enabling-optional-actions). A new variable takes effect with
the next App run.

Static sites published to GitHub Pages need Pages source **GitHub Actions** and the tag rule `v*` on the `github-pages`
environment, see [github-pages-publish](../actions/static-sites.md#github-pages-publish).

## Your first release

Push a tag `v<major>.<minor>.<patch>`, e.g. `git tag v1.0.0 && git push origin v1.0.0`. The release workflow builds,
signs (keyless Sigstore, no setup needed) and publishes the release assets, and stores a GitHub artifact attestation.
See [Releases](index.md#releases) and [Supply chain](../supply-chain/index.md).

## Checklist

| Done | Setting | Where |
| --- | --- | --- |
| ☐ | Actions settings | Settings → Actions → General |
| ☐ | CID App installed, pull request merged | [github.com/apps/cid-workflow](https://github.com/apps/cid-workflow) |
| ☐ | Branch ruleset with required review and status checks, `CODEOWNERS` | Settings → Rules → Rulesets |
| ☐ | Tag rulesets for `v*`: protection, creation | Settings → Rules → Rulesets |
| ☐ | `release` environment with tag rule `v*` and the release secrets | Settings → Environments |
| ☐ | No release secrets at repository / organization level | Settings → Secrets and variables → Actions |
| ☐ | Commit comments off, release immutability on | Settings → General |
| ☐ | Private vulnerability reporting, Dependabot alerts, Secret Protection, then Push protection | Settings → Advanced Security |
| ☐ | Code scanning failure thresholds | Settings → Advanced Security → Code scanning |

All recommended settings with background: [Securing a GitHub repository](../security/github.md).
