# Getting Started on gitlab.com

This guide sets up a project on gitlab.com with the managed CID App, from adding the App to the first release,
including the recommended security settings. Each step links to the reference page with the details. For what CID runs
and how to configure it, see the [overview](index.md). Features marked *Premium* or *Ultimate* need that tier.

## Add the CID bot user

GitLab has no installable apps, so the managed App works through a bot user. Add
[`cidverse-app`](https://gitlab.com/cidverse-app) as a member with the **Maintainer** role: on a single project
(**Manage → Members → Invite members**) or on a group, which covers every project in it.

Developer access is not enough: CID reads the project's CI/CD variables (they decide which actions are planned), which
GitLab only allows Maintainers, and only lists projects where it is Maintainer.

To stop, remove the member; the generated files stay until you delete them.

## Review and merge the merge request

CID opens a merge request from the branch `ci/cid-workflow-<cid-version>` with `.gitlab-ci.yml`,
`.cid/state-gitlab.json` and `.cid/scripts/install.sh`. Review it like any other change: the state file lists every
step with its tools, variables, network access and permissions. Then merge it.

Later CID versions and repository changes arrive as new or updated merge requests, see
[The CID pull / merge request](index.md#the-cid-pull--merge-request).

## Secure the project

Release secrets and the right to publish a release are what an attacker wants. The following settings make sure only
reviewed code reaches the default branch, only release managers can start a release and only release jobs can read
release secrets. Most of them also exist at group level: set them there to apply them to every project.

### Protected branches

Settings → Repository → Protected branches, for the default branch (and `develop`, if used):

- *Allowed to merge*: Maintainers
- *Allowed to push and merge*: No one
- *Allowed to force push*: off
- *Code owner approval* (*Premium*): on, with a `CODEOWNERS` entry for `/.gitlab-ci.yml` and `/.cid/`

Details: [Protected branches](../security/gitlab.md#protected-branches).

### Protected tags

Settings → Repository → Protected tags: tag `v*`, *Allowed to create*: Maintainers (or a release group).

A pushed `v*` tag starts the release pipeline. Protected variables are only passed to pipelines of protected branches and
tags, so this is what keeps release secrets away from other refs. Details:
[Protected tags](../security/gitlab.md#protected-tags).

### Merge requests

Settings → Merge requests:

- **Merge method**: *Fast-forward merge*
- **Merge checks**: *Pipelines must succeed* (with *Skipped pipelines are considered successful* off) and *All threads
  must be resolved*
- **Approvals** (*Premium*): a rule with at least one approval, *Prevent approval by merge request creator*, *Prevent
  approvals by users who add commits*, and *Remove all approvals* when a commit is added

Details: [Merge requests](../security/gitlab.md#merge-requests).

### Release environment and variables

1. Operate → Environments → **New environment** `release`. CID only binds release jobs to environments that exist, so
   create it before the next render.
2. Settings → CI/CD → Variables: add the release secrets, e.g. `GPG_PRIVATE_KEY`, `GPG_PASSPHRASE`, `MAVEN_*`, registry
   and publishing tokens, with environment scope `release`, *Protect variable* and *Masked and hidden*.
3. *Protected environments* (*Premium*): Settings → CI/CD → Protected environments: `release`, *Allowed to deploy*:
   Maintainers or a release group, optionally with required approvals.

Create `main` / `nightly` environments the same way if main or nightly steps need secrets (e.g. snapshot publishing), and protect every deployment environment
(`staging`, `production`, ...) before its first deployment. Don't store release secrets as group variables: every
project of the group gets them. Secrets that the main or merge request pipelines need, e.g. `SONAR_TOKEN`, stay
unscoped. Details: [Protected environments](../security/environments.md#gitlab).

### CI/CD settings

Settings → CI/CD:

| Setting | Value |
| --- | --- |
| Variables → *Minimum role to use pipeline variables* | *No one allowed*, so nobody can override variables (e.g. `CID_EGRESS_FILTER`) when running a pipeline |
| Job token permissions | *Limit access to this project* |
| Runners | with your own runners: run release and deploy jobs on *protected* runners, selected with `CID_RUNNER_TAGS_<STAGE>` |

Details: [CI/CD settings](../security/gitlab.md#cicd-settings).

### Push rules and secret detection

- Settings → Repository → Push rules (*Premium*): *Prevent pushing secret files*, *Reject unverified users*
- Secure → Security configuration → **Secret push protection** (*Ultimate*)
- Add a `SECURITY.md` that asks for a confidential issue or an e-mail instead of a public issue

Details: [Push rules](../security/gitlab.md#push-rules-premium), [Security scanning](../security/gitlab.md#security-scanning).

### Group

Require two-factor authentication or SAML SSO, grant access through group membership with the lowest role that is
enough, and prefer project or group access tokens with an expiry. Details:
[Group and instance](../security/gitlab.md#group-and-instance).

## Optional actions

Most optional actions are enabled by a CI/CD variable, e.g. `SONAR_TOKEN` for SonarQube or `MAVEN_REPO_URL` for
package publishing, see [Enabling optional actions](index.md#enabling-optional-actions). A new variable takes effect with
the next App run. Static sites are published to GitLab Pages without further setup, see
[gitlab-pages-publish](../actions/static-sites.md#gitlab-pages-publish).

## Your first release

Push a tag `v<major>.<minor>.<patch>`, e.g. `git tag v1.0.0 && git push origin v1.0.0`. The release pipeline builds,
signs (keyless Sigstore, no setup needed) and publishes the release assets to a GitLab release. See
[Releases](index.md#releases) and [Supply chain](../supply-chain/index.md).

## Checklist

| Done | Setting | Where |
| --- | --- | --- |
| ☐ | `cidverse-app` added as Maintainer, merge request merged | Manage → Members |
| ☐ | Default branch protected, code owner approval, `CODEOWNERS` | Settings → Repository → Protected branches |
| ☐ | Protected tags `v*` | Settings → Repository → Protected tags |
| ☐ | Fast-forward merge, pipelines must succeed, approvals | Settings → Merge requests |
| ☐ | `release` environment | Operate → Environments |
| ☐ | Release secrets protected, masked and hidden, scoped to `release` | Settings → CI/CD → Variables |
| ☐ | Protected environments (*Premium*) | Settings → CI/CD → Protected environments |
| ☐ | Pipeline variables: no one allowed, job token limited | Settings → CI/CD |
| ☐ | Push rules (*Premium*), secret push protection (*Ultimate*) | Settings → Repository, Secure |

All recommended settings with background: [Securing a GitLab project](../security/gitlab.md).
