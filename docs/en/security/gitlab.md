# Securing a GitLab Project

Recommended project settings for projects built with CID. They cover who can change the code and the release tags,
which jobs can read secrets, and what GitLab checks before a merge. Features marked *Premium* or *Ultimate* need that
tier. Most settings also exist at group level: set them there to apply them to every project.

To set up a new project step by step, follow [Getting started on gitlab.com](../getting-started/gitlab.md).

## Protected branches

Settings → Repository → Protected branches

| Branch | Allowed to merge | Allowed to push and merge | Allowed to force push | Code owner approval |
| --- | --- | --- | --- | --- |
| default branch (`main`) | Maintainers | No one | off | on (*Premium*) |
| `develop`, if used | Maintainers (or Developers + Maintainers) | No one | off | on (*Premium*) |

With code owner approval, add a `CODEOWNERS` entry for `/.gitlab-ci.yml` and `/.cid/`, so pipeline changes need an
owner's approval.

## Protected tags

Settings → Repository → Protected tags

Tag `v*`, *Allowed to create*: Maintainers (or a release group).

A pushed `v*` tag starts the release pipeline. Protected tags can't be deleted by users without access, and
[protected variables](environments.md#gitlab) are only passed to pipelines of protected branches and tags, so this is
what keeps release secrets away from other refs.

## Merge requests

Settings → Merge requests

- **Merge method**: *Fast-forward merge*.
- **Squash commits when merging**: *Require* (or *Encourage*).
- **Merge checks**:
  - *Pipelines must succeed*, with *Skipped pipelines are considered successful* off
  - *All threads must be resolved*

### Approvals (Premium)

Settings → Merge requests → Merge request approvals

- An approval rule with 1 or more required approvals, depending on the team size.
- Approval settings:
  - *Prevent approval by merge request creator*
  - *Prevent approvals by users who add commits*
  - *Prevent editing approval rules in merge requests*
  - *When a commit is added*: *Remove all approvals*

## Push rules (Premium)

Settings → Repository → Push rules

- *Prevent pushing secret files*
- *Reject unverified users*
- *Reject unsigned commits* (optional): only if every contributor and bot signs.

## CI/CD settings

Settings → CI/CD

| Setting | Value |
| --- | --- |
| Variables | release and deployment secrets *Protected*, *Masked and hidden* and scoped to their environment, see [Protected environments](environments.md#gitlab) |
| Variables → *Minimum role to use pipeline variables* | *No one allowed*: nobody can override variables (e.g. `CID_EGRESS_FILTER`) when running a pipeline |
| Job token permissions | *Limit access to this project*, with only the projects that really need access in the allowlist |
| Runners | run release and deploy jobs on *protected* runners (only jobs of protected branches and tags), selected with `CID_RUNNER_TAGS_<STAGE>`, see [Runner tags](../app/server-gitlab.md#runner-tags) |
| Protected environments (*Premium*) | `release` and production deployment environments, see [Protected environments](environments.md#gitlab) |

Merge requests from forks run their pipelines in the fork, without the parent project's variables. Run them in the
parent project only after reviewing the changes.

## Security scanning

- CID's secret, dependency and code scanners run in the pipeline. GitLab shows their results as code quality reports
  in the merge request.
- **Secret push protection** (*Ultimate*): Secure → Security configuration. Blocks pushes that contain known secret
  types.
- **Vulnerability reports**: GitLab has no private reporting form. Add a `SECURITY.md` that asks for a confidential
  issue or an e-mail instead of a public issue.

## Dependency updates

Use [Renovate](https://docs.renovatebot.com/) for the project's dependencies. The generated `.gitlab-ci.yml` is updated
by the CID App, not by Renovate.

## Group and instance

- Require two-factor authentication for the group (Settings → General → Permissions), or SAML SSO (*Premium*).
- Grant access through group membership, with the lowest role that is enough.
- Use project or group access tokens with an expiry instead of personal access tokens.
- Define protected branches, approval rules and push rules at group level so new projects get them.
- Avoid group variables for release and deployment secrets. Every project of the group and its subgroups gets them,
  environment scopes on group variables need *Premium*, and protected environments are configured per project: a
  maintainer of any project in the group can create a `release` environment without protection and read the secret.
  Store them as protected, environment-scoped project variables, see [Protected environments](environments.md#gitlab).
