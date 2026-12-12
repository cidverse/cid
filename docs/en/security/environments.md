# Protected Environments

Repository and organization secrets on GitHub, and unprotected CI/CD variables on GitLab, are readable by any pipeline
of the repository. Anyone who can push a branch, including a compromised account or a leaked token, can add a workflow
that dumps them. Store release and deployment secrets in **environments** instead. Only jobs bound to the environment
get them, and the environment decides which refs and people may run those jobs.

## Environments used by CID

| Steps | Environment |
| --- | --- |
| Release workflow (tags) | `release` |
| Main workflow (default branch) | `main` |
| Nightly workflow | `nightly` |
| Pull Request workflow | none |
| `deploy` steps of a [deployment module](../actions/helm.md#deployment-modules) | the deployment environment of the module, same name |
| `github-pages-publish` | `github-pages` |

- The workflow environments are named after the workflow type: `main` is used whatever the default branch is called.
- A main, release or nightly step runs in `main` / `release` / `nightly` only if it declares a variable that is defined
  in that environment, e.g. `sign-artifacts` once `GPG_PRIVATE_KEY` is an environment secret, or `gradle-publish` once
  `MAVEN_REPO_SNAPSHOT_PASSWORD` is a secret of `main`. Other steps (build, test, lint)
  don't, so they need no approval and never see its secrets.
- [Rules](../concepts/rules.md#environments) see the variables of these environments (secrets as `***`). Moving a
  secret from the repository into `release` keeps the action enabled.
- `main`, `release` and `nightly` are only used if they exist. Otherwise GitHub and GitLab would create them on first use,
  without protection. Create the environment first, then re-render the pipeline.
- Deployment environments are always used, with the module's name. Create and protect them before the first deployment.
- Rules that only match with the variables of one environment still create a step per matching environment
  (`release-.*`, `pr-.*`, `nightly-.*`), see [Rules: environments](../concepts/rules.md#environments).

## GitHub

1. **Create the environments**: Settings → Environments → New environment: `release`, `main` / `nightly` if needed,
   and every deployment environment (`dev`, `staging`, `production`, ...).
2. **Deployment branches and tags**: choose *Selected branches and tags*. `release`: tag rule `v*`. `main` / `nightly`:
   the default branch (and `develop` if it exists). Deployment environments: the refs that deploy them, usually the tag rule `v*`.
3. **Required reviewers** (optional): add people or teams and enable *Prevent self-review*. Use it at least for
   production deployments.
4. **Move the secrets**: add release secrets (`GPG_PRIVATE_KEY`, `MAVEN_*`, registry and publishing tokens) and
   deployment secrets (`KUBECONFIG_*`) as environment secrets. Then **delete the repository / organization copies**:
   an environment secret only wins inside the environment, the repository copy stays readable everywhere.
5. **Protect the release tags**: Settings → Rules → Rulesets → New tag ruleset for `v*`. Restrict creations, updates
   and deletions, and add only release managers to the bypass list. Without it, anyone with write access can push a
   `v*` tag and pass the environment's tag rule. More repository settings: [Securing a GitHub repository](github.md).

Environments, environment secrets and branch / tag rules in private repositories need GitHub Pro, Team or Enterprise.
Required reviewers in private repositories need GitHub Enterprise.

## GitLab

1. **Create the environments**: Operate → Environments → New environment: `release`, `main` / `nightly` if needed. GitLab only
   lists environments that exist, so CID doesn't bind jobs to one before it's created. Deployment environments are
   created by their first deployment, but protect them in advance (step 4).
2. **Scope the variables**: Settings → CI/CD → Variables: set the environment scope to `release` (or the deployment
   environment), and enable *Protect variable* and *Masked* (or *Masked and hidden*).
3. **Protect the release tags**: Settings → Repository → Protected tags: `v*`, *Allowed to create*: Maintainers. Protected
   variables are only passed to pipelines of protected branches and tags.
4. **Protected environments** (Premium): Settings → CI/CD → Protected environments: `release` and production
   deployment environments, *Allowed to deploy*: Maintainers or a release group, optionally with required approvals.

Each job bound to an environment creates a deployment in it, so the environment lists every release. More project
settings: [Securing a GitLab project](gitlab.md).

## What stays in the repository

Secrets that the pull request workflow needs, e.g. `SONAR_TOKEN`, can't be in an environment: that workflow doesn't use
one. Keep them at repository level, scoped to a token with the least privileges. Secrets only the main workflow needs,
e.g. snapshot publishing credentials, can move to `main`.
