# Securing a GitHub Repository

Recommended repository settings for projects built with CID. They cover who can change the code and the release tags,
which workflows can read secrets, and what GitHub scans for you. Use **rulesets** for all of it: they replace classic
branch protection rules and the removed tag protection rules, can be defined once for the whole organization, and show
in the UI who bypassed them.

Some features need a paid plan in private repositories (environment protection rules, GitHub Secret Protection,
GitHub Code Security); in public repositories they are free.

To set up a new repository step by step, follow [Getting started on github.com](../getting-started/github.md).

## Branch ruleset

Settings → Rules → Rulesets → New ruleset → **New branch ruleset**

Or import <a href="/rulesets/github-branch-ruleset.json" download>github-branch-ruleset.json</a> (New ruleset → **Import a ruleset**): everything below except status checks, code scanning
and signed commits, which depend on the repository. With only one maintainer, nobody can approve their pull requests:
<a href="/rulesets/github-branch-ruleset-single-maintainer.json" download>github-branch-ruleset-single-maintainer.json</a> additionally lets the *Admin* role bypass the rules for pull requests only, so
merges without approval work and direct pushes stay blocked.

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

## Tag rulesets

Settings → Rules → Rulesets → New ruleset → **New tag ruleset**, twice, both with **Target tags** `v*` (the release
tags). The bypass list applies to all rules of a ruleset, so the rules that nobody may bypass need their own ruleset.

| Ruleset | Rules | Bypass list | Import |
| --- | --- | --- | --- |
| Protection | **Restrict updates**, **Restrict deletions**, **Block force pushes** | empty | <a href="/rulesets/github-tag-protection-ruleset.json" download>github-tag-protection-ruleset.json</a> |
| Creation | **Restrict creations** | the people or team who may release, e.g. the *Maintain* and *Admin* roles | <a href="/rulesets/github-tag-creation-ruleset.json" download>github-tag-creation-ruleset.json</a> |

Import a file with New ruleset → **Import a ruleset**. Release tags then can't be moved or deleted, not even by admins
(short of disabling the ruleset); fix a broken release with a new version.

A pushed `v*` tag starts the release workflow. Without these rulesets, anyone with write access can trigger a release
and pass the tag rule of the `release` environment.

## Environments

Keep release and deployment secrets in the `release` environment and in deployment environments instead of repository
or organization secrets, so a workflow pushed on a branch can't read them. Setup:
[Protected environments](environments.md#github).

## General settings

Settings → General

| Section | Setting | Value |
| --- | --- | --- |
| Commits | Allow comments on individual commits | off |
| Releases | Enable release immutability | on |

- **Commit comments** sit outside pull requests and reviews: they are easy to miss, can't be required to be resolved
  and are a common channel for spam. Discussions belong in pull requests and issues.
- **Release immutability**: a published release can't get new or changed assets, and its tag can't be moved or
  deleted. CID publishes releases as a draft first and only publishes them after all assets are uploaded, so it works
  with immutable releases.

## Actions settings

Settings → Actions → General

| Setting | Value |
| --- | --- |
| Actions permissions | *Allow selected actions and reusable workflows*: actions created by GitHub and `step-security/harden-runner@*` (the actions of CID's workflows) |
| Require actions to be pinned to a full-length commit SHA | on: CID pins every action by commit hash |
| Fork pull request workflows | *Require approval for all external contributors* |
| Workflow permissions | *Read repository contents and packages permissions*: CID grants write scopes per job |
| Allow GitHub Actions to create and approve pull requests | off |

The SHA pinning requirement is a checkbox below the allowed actions. With it, GitHub rejects every `uses:` that
references a tag or branch: a tag can be moved to malicious code at any time (as in the `tj-actions/changed-files`
compromise), a commit SHA can't. It also covers workflows written by hand next to CID's.

Set these in the organization settings to apply them to every repository.

## Advanced Security

Settings → Advanced Security

- **Private vulnerability reporting**: on, so findings reach you as a draft security advisory, not as a public issue.
- **Dependency graph** and **Dependabot alerts**: on.
- **Secret Protection**: enable it first; it continuously scans the repository for exposed secrets. Then enable
  **Push protection** below it, which blocks pushes that contain supported secret types. Enable validity checks where
  available.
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
