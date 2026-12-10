# CI Normalization (normalizeci)

Every CI system describes the current build differently: GitHub Actions has `GITHUB_REF`, GitLab CI has
`CI_COMMIT_REF_NAME`, a local checkout has only git. [normalizeci](https://github.com/cidverse/normalizeci) turns all of
them into one set of `NCI_*` variables. CID and every action read only these variables, never the CI system's own,
which is why the same plan runs unchanged on GitHub, GitLab or a laptop.

```
GITHUB_* / CI_* / git ──► normalizeci ──► NCI_* ──► rules, actions, provenance, SBOM, release
```

## Supported environments

normalizeci checks the environment in order and uses the first normalizer that matches:

| Normalizer | Detected by |
| --- | --- |
| AppVeyor | `CI_SERVICE_NAME=appveyor` |
| Azure DevOps | `TF_BUILD=True` |
| CircleCI | `CIRCLECI=True` |
| GitHub Actions | `GITHUB_ACTIONS=true` |
| GitLab CI | `GITLAB_CI=true` |
| Local git | always (fallback): values come from the git repository in the project directory |

Every normalizer combines the CI variables with information from the local git repository (commit, author, ref,
status), so the result is complete even when the CI system doesn't provide a value.

## Variables

All variables are strings. `cid info` prints the values for the current repository.

### Service and worker

| Variable | Description |
| --- | --- |
| `NCI` | `true` once the environment has been normalized |
| `NCI_VERSION` | normalizeci spec revision |
| `NCI_SERVICE_NAME`, `NCI_SERVICE_SLUG` | CI system, e.g. `GitHub Actions` / `github-actions`, `GitLab CI` / `gitlab-ci`, `Local Git Repository` / `local-git` |
| `NCI_WORKER_ID`, `NCI_WORKER_NAME`, `NCI_WORKER_TYPE`, `NCI_WORKER_VERSION` | runner identity |
| `NCI_WORKER_OS`, `NCI_WORKER_ARCH` | runner OS / image and architecture (e.g. `linux/amd64`) |

### Pipeline

| Variable | Description |
| --- | --- |
| `NCI_PIPELINE_ID`, `NCI_PIPELINE_URL` | pipeline id and URL |
| `NCI_PIPELINE_TRIGGER` | `cli`, `manual`, `push`, `trigger`, `api`, `schedule`, `merge_request`, `build`, `unknown` |
| `NCI_PIPELINE_STAGE_ID`, `NCI_PIPELINE_STAGE_NAME`, `NCI_PIPELINE_STAGE_SLUG` | current stage |
| `NCI_PIPELINE_JOB_ID`, `NCI_PIPELINE_JOB_NAME`, `NCI_PIPELINE_JOB_SLUG`, `NCI_PIPELINE_JOB_STARTED_AT` | current job |
| `NCI_PIPELINE_ATTEMPT` | attempt number of the run |
| `NCI_PIPELINE_CONFIG_FILE` | pipeline configuration file |
| `NCI_INPUT_*` | pipeline inputs (e.g. workflow dispatch inputs) |

### Repository

| Variable | Description |
| --- | --- |
| `NCI_REPOSITORY_KIND` | version control system (`git`) |
| `NCI_REPOSITORY_REMOTE` | remote URL, `local` without a remote |
| `NCI_REPOSITORY_HOST_SERVER`, `NCI_REPOSITORY_HOST_SERVER_SLUG` | e.g. `github.com` / `github-com` |
| `NCI_REPOSITORY_HOST_TYPE` | `github`, `gitlab`, ... |
| `NCI_REPOSITORY_STATUS` | `clean` or `dirty` |

### Project

| Variable | Description |
| --- | --- |
| `NCI_PROJECT_ID` | project id on the host |
| `NCI_PROJECT_UID` | host slug + id, unique across hosts (e.g. `github-com-123456`) |
| `NCI_PROJECT_NAME`, `NCI_PROJECT_NAME_SLUG` | project name |
| `NCI_PROJECT_PATH`, `NCI_PROJECT_PATH_SLUG` | namespace and name, e.g. `cidverse/cid` |
| `NCI_PROJECT_NAMESPACE`, `NCI_PROJECT_NAMESPACE_SLUG` | namespace |
| `NCI_PROJECT_DIR` | project directory on the local filesystem |
| `NCI_PROJECT_URL` | project web URL |
| `NCI_PROJECT_DEFAULT_BRANCH` | default branch |
| `NCI_PROJECT_DESCRIPTION`, `NCI_PROJECT_TOPICS` | description and topics |
| `NCI_PROJECT_ISSUE_URL` | issue link template with an `{ID}` placeholder |
| `NCI_PROJECT_STARGAZERS`, `NCI_PROJECT_FORKS` | star and fork count |
| `NCI_PROJECT_PAGES_URL` | GitHub / GitLab Pages URL, used for static sites |

### Commit

| Variable | Description |
| --- | --- |
| `NCI_COMMIT_REF_TYPE` | `branch` or `tag` |
| `NCI_COMMIT_REF_NAME`, `NCI_COMMIT_REF_SLUG` | branch or tag name |
| `NCI_COMMIT_REF_PATH` | type and name, e.g. `branch/main`, `tag/v1.2.3` |
| `NCI_COMMIT_REF_VCS` | full ref, e.g. `refs/heads/main` |
| `NCI_COMMIT_REF_RELEASE` | release version: tag without leading `v` (`1.2.3`), otherwise derived from the branch (`feature-abc`) |
| `NCI_COMMIT_HASH`, `NCI_COMMIT_HASH_SHORT` | commit hash, short form has 8 characters |
| `NCI_COMMIT_AUTHOR_NAME`, `NCI_COMMIT_AUTHOR_EMAIL` | author |
| `NCI_COMMIT_COMMITTER_NAME`, `NCI_COMMIT_COMMITTER_EMAIL` | committer |
| `NCI_COMMIT_TITLE`, `NCI_COMMIT_DESCRIPTION` | commit message |
| `NCI_COMMIT_COUNT` | number of commits on the ref, usable as build number |
| `NCI_COMMIT_TIMESTAMP` | commit time, UTC RFC 3339 (e.g. `2024-01-02T15:04:05Z`) |

### Merge request

Only set in merge / pull request pipelines.

| Variable | Description |
| --- | --- |
| `NCI_MERGE_REQUEST_ID`, `NCI_MERGE_REQUEST_TITLE` | merge request id and title |
| `NCI_MERGE_REQUEST_SOURCE_BRANCH_NAME`, `NCI_MERGE_REQUEST_SOURCE_HASH` | source branch and commit |
| `NCI_MERGE_REQUEST_TARGET_BRANCH_NAME`, `NCI_MERGE_REQUEST_TARGET_HASH` | target branch and commit |

### Flags

| Variable | Description |
| --- | --- |
| `NCI_DEPLOY_FREEZE` | deploy freeze is active |

### Project details

Some project values (description, topics, default branch, pages URL) aren't part of the CI environment. normalizeci
fetches them from the GitHub / GitLab API of the repository host, using the job's own token where possible:

| Host | Token, first match |
| --- | --- |
| GitHub | `<HOST>_TOKEN` (e.g. `GITHUB_COM_TOKEN`), `GITHUB_TOKEN` inside GitHub Actions for the same server, `GH_TOKEN` |
| GitLab | `<HOST>_TOKEN` (e.g. `GITLAB_COM_TOKEN`), `GITLAB_TOKEN`, `CI_JOB_TOKEN` inside GitLab CI for the same server |

Without a remote (`NCI_REPOSITORY_REMOTE=local`) no lookup happens.

## How CID uses it

- **Environment**: CID normalizes when it builds its context and keeps only the `NCI_*` keys of the result. On top
  come `CID_CONVENTION_*`, the `env` of `cid.yml` and, outside App renders, a `.env` file in the working directory and
  the process environment, see [Environment priority](../configuration/project-config.md#environment-priority).
- **Rules**: the main `NCI_*` variables are top-level [rule variables](rules.md#variables), all of them are in the `ENV`
  map, e.g. `NCI_COMMIT_REF_TYPE == "tag"`.
- **Actions**: an action always sees `NCI_*`, plus only the variables it declares (`access.env`); container actions get
  the same set through the REST API.
- **Supply chain**: provenance, SBOM supplier and creation time, and release metadata are built from `NCI_*` values
  (e.g. `NCI_COMMIT_TIMESTAMP` makes SBOMs reproducible per commit).
- **App renders**: `cid app-run` / `cid app-server` normalize in isolated mode: only `PATH` and `HOME` of the process
  environment are passed, so the local git normalizer describes the cloned repository and server credentials never
  reach the rule context.
