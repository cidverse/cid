# Securing a GitHub Repository

Recommended repository settings for projects built with CID. They cover who can change the code and the release tags,
which workflows can read secrets, and what GitHub scans for you. Use **rulesets** for all of it: they replace classic
branch protection rules and the removed tag protection rules, can be defined once for the whole organization, and show
in the UI who bypassed them.

Some features need a paid plan in private repositories (environment protection rules, GitHub Secret Protection,
GitHub Code Security); in public repositories they are free.

## Branch ruleset

Settings → Rules → Rulesets → New ruleset → **New branch ruleset**

- **Target branches**: *Include default branch*, plus `develop` if you use it.
- **Bypass list**: empty. If CID should [auto-merge](../app/index.md#auto-merge) its workflow pull requests, add the CID GitHub App
  with *For pull requests only*.
- Enable:
  - **Restrict deletions** and **Block force pushes**
  - **Require linear history**
  - **Require a pull request before merging**:
    - *Required approvals*: 1 or more, depending on the team size
    - *Dismiss stale pull request approvals when new commits are pushed*
    - *Require review from Code Owners*, with a `CODEOWNERS` entry for `/.github/` and `/.cid/`, so changes to
      workflows need an owner's approval
    - *Require approval of the most recent reviewable push*
    - *Require conversation resolution before merging*
  - **Require status checks to pass**: the jobs of the CID pull request workflow. CID renders the jobs from the
    detected modules, so update the list when modules are added or removed.
  - **Require code scanning results** (optional): the tools whose SARIF reports CID uploads, with the thresholds below.
  - **Require signed commits** (optional): only if every contributor and bot signs.

## Tag ruleset

Settings → Rules → Rulesets → New ruleset → **New tag ruleset**

- **Target tags**: include by pattern `v*` (the release tags).
- **Bypass list**: the people or team who may release, e.g. the *Maintain* or *Admin* role.
- Enable **Restrict creations**, **Restrict updates** and **Restrict deletions**.

A pushed `v*` tag starts the release workflow. Without this ruleset, anyone with write access can trigger a release
and pass the tag rule of the `release` environment.

## Environments

Keep release and deployment secrets in the `release` environment and in deployment environments instead of repository
or organization secrets, so a workflow pushed on a branch can't read them. Setup:
[Protected environments](environments.md#github).

## Immutable releases

Settings → General → Releases → **Enable release immutability**

A published release can't get new or changed assets, and its tag can't be moved or deleted. CID publishes
releases as a draft first and only publishes them after all assets are uploaded, so it works with immutable releases.

## Actions settings

Settings → Actions → General

| Setting | Value |
| --- | --- |
| Actions permissions | *Allow selected actions and reusable workflows*: actions created by GitHub and `step-security/harden-runner@*` (the actions of CID's workflows) |
| Require actions to be pinned to a full-length commit SHA | on: CID pins every action by commit hash |
| Fork pull request workflows | *Require approval for all external contributors* |
| Workflow permissions | *Read repository contents and packages permissions*: CID grants write scopes per job |
| Allow GitHub Actions to create and approve pull requests | off |

Set these in the organization settings to apply them to every repository.

## Advanced Security

Settings → Advanced Security

- **Private vulnerability reporting**: on, so findings reach you as a draft security advisory, not as a public issue.
- **Dependency graph** and **Dependabot alerts**: on.
- **Secret Protection**: enable secret scanning and **push protection**, which blocks pushes that contain known
  secret types. Enable validity checks where available.
- **Code scanning**: CID uploads the SARIF reports of its scanners. Under *Protection rules → Check runs failure
  threshold*, set *Security alert severity* to *High or higher* (or *Medium or higher*) and *Standard alert severity*
  to *Only errors*.

## Dependency updates

Use [Renovate](https://docs.renovatebot.com/) or Dependabot version updates for the project's dependencies. The
generated CID workflows and their pinned actions are updated by the CID App, not by these tools.

## Organization

- Require two-factor authentication, or SSO with your identity provider.
- Set the base permission for members to *Read*, and grant write access through teams.
- Allow only fine-grained personal access tokens with an expiry, and require approval for them.
- Define the rulesets and Actions settings above once at organization level, targeting all repositories.
- Avoid organization secrets for release and deployment credentials. Environments exist only per repository, so an
  organization secret can't be bound to one: every workflow of every selected repository reads it on any branch, without
  deployment branch rules or required reviewers. Store them as environment secrets in each repository, see
  [Protected environments](environments.md#github).
