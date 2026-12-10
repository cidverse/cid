# Getting Started

CID generates and maintains the CI pipelines of your repositories. It detects what a repository contains (Go, Java,
.NET, Python, Node, Rust, Helm, ...), renders GitHub Actions / GitLab CI pipelines for it and keeps them up to date
through pull / merge requests. You don't write pipeline files and usually never run `cid` yourself.

## Choose a setup

| Setup | For | How to start |
| --- | --- | --- |
| Managed App on github.com | repositories on github.com | [install the GitHub App](#githubcom) |
| Managed App on gitlab.com | projects on gitlab.com | [add the `cidverse-app` user](#gitlabcom) |
| Self-hosted | GitHub Enterprise, self-managed GitLab, or your own policies (mirrors, runners) | [run the App yourself](#self-hosted) |

### github.com

1. Install the [CID workflow generator](https://github.com/apps/cid-workflow) GitHub App on your account or
   organization, for all repositories or only selected ones.
2. Wait for the pull request from CID (branch `ci/cid-workflow-<cid-version>`), review it and merge it.

To stop, uninstall the App or remove the repository from its selection; the generated files stay until you delete them.

### gitlab.com

GitLab has no installable apps, so the managed App works through a bot user:

1. Add [`cidverse-app`](https://gitlab.com/cidverse-app) as a member with the **Maintainer** role: on a single project
   (**Manage → Members → Invite members**) or on a group, which covers every project in it.
2. Wait for the merge request from CID (branch `ci/cid-workflow-<cid-version>`), review it and merge it.

Developer access is not enough: CID reads the project's CI/CD variables (they decide which actions are planned), which
GitLab only allows Maintainers, and only lists projects where it is Maintainer.

To stop, remove the member; the generated files stay until you delete them.

### Self-hosted

You run `cid app-run` (commits pipelines through merge requests, GitHub and GitLab) or `cid app-server` (serves GitLab
pipelines on demand, nothing committed) with your own GitHub App or bot user. See
[Workflow generator (App)](app/index.md) and [GitLab server mode](app/server-gitlab.md).

With `cid app-server`, a project only commits a small bootstrap `.gitlab-ci.yml` and gets no merge requests, see
[GitLab CI: server mode](app/gitlab.md#server-mode). Everything else on this page applies unchanged.

## The CID pull / merge request

CID detects the [modules](concepts/repoanalyzer.md) of the repository, plans the [main workflow](workflows/main.md)
for them and commits the result:

| Platform | Files |
| --- | --- |
| GitHub | `.github/workflows/cid-*.yml` (one per workflow), `.cid/state-github.json`, `.cid/scripts/install.sh` |
| GitLab | `.gitlab-ci.yml`, `.cid/state-gitlab.json`, `.cid/scripts/install.sh` |

Review it like any other change: the state file lists every step with its tools, environment variables, network access
and permissions. Later CID versions and repository changes that affect the pipeline arrive the same way, as a new or
updated pull / merge request. Merge it, or let CID [auto-merge](#generator-settings) it after a delay.

Don't edit the generated files: the next render overwrites them.

## What runs by default

| Pipeline | Trigger | What runs |
| --- | --- | --- |
| Main | push to the default branch | build, test, lint, scan; package publishing (snapshots) if a repository is configured |
| Pull request | pull / merge request | build, test, lint, scan |
| Release | tag `v1.2.3` | build, test, scan, SBOMs, checksums, signing, changelog, release, package publishing, Pages, deployments |
| Nightly | weekly schedule | build, test, lint, scan |

Which actions run depends on the detected build systems; see the [action catalog](actions/index.md) and the full
[schedule](workflows/main.md#what-runs-when). `cid plan generate` shows the plan locally, see
[Running CID locally](cli/local.md).

## Configuring your project

Everything is configured through files in the repository or through CI/CD variables, never by editing the generated
files.

### Controlling what is detected

- **Exclude directories**: add them to `.cidignore` (same syntax as `.gitignore`). `testdata` directories are always
  ignored. See [Module detection](concepts/repoanalyzer.md#scanning).
- **Several modules**: every build file becomes its own module with its own steps. Nested Gradle / Maven projects are
  submodules of their root project.

### Enabling optional actions

Most optional actions are switched on by setting a CI/CD variable. Rules are evaluated when the pipeline is rendered,
so a new variable takes effect with the **next render** (next App run, or next cache refresh in server mode).

| Goal | Variables | Docs |
| --- | --- | --- |
| SonarQube / SonarCloud analysis | `SONAR_TOKEN` (+ `SONAR_ORGANIZATION`, `SONAR_PROJECTKEY`, `SONAR_HOST_URL`) | [sonarqube-scan](actions/scanning.md#sonarqube-scan) |
| Publish Maven / Gradle packages | `MAVEN_REPO_URL` (or `MAVEN_REPO_RELEASE_URL` / `MAVEN_REPO_SNAPSHOT_URL`) + credentials | [Java](actions/java.md#gradle-publish) |
| Publish Helm charts | `HELM_OCI_REPOSITORY` or `HELM_NEXUS_URL` | [Helm](actions/helm.md) |
| GPG instead of keyless signing | `GPG_PRIVATE_KEY`, `GPG_PASSPHRASE` | [Signing](supply-chain/signing.md#choosing-a-signing-method) |
| Disable keyless Sigstore signing | `CID_SIGSTORE_SIGN=false` | [Signing](supply-chain/signing.md#sigstore-keyless) |
| SBOM supplier | `CID_SBOM_SUPPLIER` | [CID SBOM](supply-chain/sbom.md) |
| Pages site URL / module | `CID_SITE_URL`, `CID_PAGES_MODULE` | [Static sites](actions/static-sites.md#variables) |

Every action page lists the variables the action reads. An action only sees `NCI_*` and the variables it declares,
see [Environment variables](configuration/environment-variables.md#action-environment).

### Secrets

- **GitHub**: store secrets as repository / organization **secrets**, other settings as secrets or **variables**. The
  generated job passes each variable an action declares (`secrets.NAME`, or `secrets.NAME || vars.NAME`).
- **GitLab**: store them as project / group CI/CD variables (masked, protected as needed). Jobs inherit them, CID
  filters them per action.
- Values can also be stored encrypted (`ENC[pgp:...]`) in variables, `cid.yml` or deployment files, see
  [Secret management](security/secret-management.md).

Rules only see whether a secret is set, never its value.

### Releases

Push a tag `v<major>.<minor>.<patch>`. The release pipeline builds, signs and publishes the release assets of every
module (binaries, SBOMs, attestation, checksums, changelog) to a GitHub / GitLab release. Details:
[Release actions](actions/release.md), [Supply chain](supply-chain/index.md).

Signing needs no setup on github.com and gitlab.com (keyless Sigstore). Static sites additionally need a one-time
[GitHub Pages setup](actions/static-sites.md#github-pages-publish).

### Deployments

The `deploy` stage runs in release pipelines. Deployment steps are planned once per deployment **environment** of the
repository (GitHub / GitLab environments) whose name matches `release-.*` and whose variables configure the deployment
(see [Rules: environments](concepts/rules.md#environments)). Environment secrets, protection rules and approvals apply
as usual.

- Helm: deployment modules from `.env-<environment>` files or a helmfile, see [Helm](actions/helm.md#deployment-modules).
- Ansible: see [Ansible](actions/ansible.md).

### Generator settings

The App reads some settings from **project** CI/CD variables, overriding its defaults:

| Variable | Effect |
| --- | --- |
| `CID_RUNNER_TAGS`, `CID_RUNNER_TAGS_<STAGE>` | runner tags of the generated GitLab jobs |
| `CID_EGRESS_FILTER` | `block` (default), `audit` or `off`: [egress filter](security/egress-filter.md) of GitLab jobs |
| `CID_AUTO_MERGE_AFTER` | auto-merge the CID merge request after this delay, `0` disables |

See [Generator settings](configuration/environment-variables.md#generator-settings).

### Network access

Each job may only reach the hosts its actions declare, plus the platform's own hosts (GitHub: harden-runner, GitLab:
egress filter). If a build needs another host (e.g. a private package repository), it usually comes from the build file
(module repositories are allowed automatically) or from a URL variable the action declares (e.g. `MAVEN_REPO_URL`).
Otherwise ask the operator of the App: the allow list is fixed when the pipeline is rendered and can't be widened by the project.
See [Security](security/index.md#network-allow-lists).

## Release channels

New CID versions arrive as new pull / merge requests. By default a repository gets stable releases. To get earlier
releases, add a topic to the repository (GitHub: **About → Topics**, GitLab: **Settings → General → Topics**):

| Topic | Channel |
| --- | --- |
| – | `production`: stable releases (default) |
| `cid-wf-beta` | `beta`: releases before they become stable |
| `cid-wf-alpha` | `alpha`: the newest releases, only for the CID project's own namespaces (other repositories stay on `production`) |

Remove the topic to go back to `production`.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| An action doesn't run | Its rules: build system, workflow type, required variable. Variables only count after the next render. `cid plan generate` [locally](cli/local.md) shows the plan without a workflow type. |
| A job can't reach a host | The step's network access in the state file; `egress.json` in the job artifacts (GitLab) lists denied requests. |
| A secret is empty in the job | The action must declare the variable; on GitHub it must be a secret or variable of the repository / organization / environment. |
| GitLab job `cid-pipeline-error` | Server mode could not render the pipeline, the job log says why, see [troubleshooting](app/server-gitlab.md#troubleshooting). |

## Next steps

- [Action catalog](actions/index.md): what runs for your build system and how to configure it
- [Main workflow](workflows/main.md): stages, workflow types and what runs when
- [Supply chain](supply-chain/index.md): what a release contains and how to verify it
- [Running CID locally](cli/local.md): run the plan or a single step on your machine
