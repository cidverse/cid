# Environment Variables

## Normalized CI variables (`NCI_*`)

CID normalizes the variables of the CI system (GitHub Actions, GitLab CI, local git, ...) into one set of `NCI_*`
variables, so actions work the same everywhere. Every action receives them. The full list is on the
[CI normalization](../concepts/normalizeci.md#variables) page.

## Action environment

An action only sees `NCI_*` plus the variables its metadata declares in `access.env`; container
actions receive the same filtered set. Declarations can be:

| Flag | Effect |
| --- | --- |
| `secret` | value is [redacted](../security/redaction.md) from logs; GitHub workflows read it from `secrets.NAME` |
| `required` | documented as required (actions validate their own config) |
| `pattern` | the name is a regex (e.g. `KUBECONFIG_.*_BASE64`); not rendered into GitHub workflows |
| `networkURL` | the host of the plan-time value is added to the step's network allow list |

How values reach generated jobs:

- **GitHub**: `GITHUB_TOKEN` always, plus every non-pattern declared variable: secrets as `${{ secrets.NAME }}`,
  others as `${{ secrets.NAME || vars.NAME }}`. Declaring a variable is all it takes to make it available.
- **GitLab**: jobs inherit all project / group / instance CI/CD variables; CID filters them per action at runtime.

Each action page in the [catalog](../actions/index.md) lists its variables.

## Encoded and encrypted values

Values can be stored as `ENC[base64:...]` or `ENC[pgp:...]`, see
[Secret management](../security/secret-management.md#encoded-and-encrypted-values).

## Project settings

Set as CI/CD variables (or in `cid.yml` `env:` / `.env` locally) to change CID's behavior for a project.

| Variable | Description |
| --- | --- |
| `CID_SIGSTORE_SIGN` | `false` disables keyless Sigstore signing |
| `CID_SBOM_SUPPLIER` | supplier organization in the CID SBOM |
| `CID_SITE_URL` | public base URL of static sites, overrides `NCI_PROJECT_PAGES_URL` ([static sites](../actions/static-sites.md#base-url)) |
| `CID_PAGES_MODULE` | module whose site is deployed to Pages, if several modules build a site |
| `CID_EGRESS_FILTER` | `off`, `audit`, `block`: mode of the [egress filter](../security/egress-filter.md) for `cid plan execute` |
| `CID_PROXY_JVM` | JVM proxy options, passed to JVM based scanners (e.g. `SONAR_SCANNER_OPTS`) |
| `CID_TEMP_DIR` | temp directory for steps |
| `CID_CERT_MOUNT_DIR` | copy CA certificates here before mounting them into containers (docker-in-docker workaround) |
| `CID_MIRROR_URL` | install script: download CID releases from a mirror |
| `CID_SECRET_PGP_PRIVATE_KEY`, `CID_SECRET_PGP_PRIVATE_KEY_PASSWORD` | key for [`ENC[pgp:...]` values](../security/secret-management.md#encrypting-with-openpgp) |

## Set by CID

Don't set these yourself.

| Variable | Description |
| --- | --- |
| `CID_WORKFLOW_TYPE` | workflow type, set by the generator when planning (rules only) |
| `CID_WORKFLOW` | workflow name in generated GitHub jobs |
| `CID_LOGLEVEL` | log level of generated jobs (GitHub: from the manual trigger input) |
| `CID_PLAN_<WORKFLOW>` | embedded plan in server-rendered GitLab pipelines |
| `CID_CONVENTION_BRANCHING`, `CID_CONVENTION_COMMIT` | conventions from `cid.yml` |
| `CID_API_ADDR`, `CID_API_SOCKET`, `CID_API_SECRET` | set for container actions: how to reach the CID API |
| `CID_EGRESS_FILTER_ACTIVE`, `CID_EGRESS_CA_BUNDLE`, `CID_EGRESS_JAVA_TRUSTSTORE` | set inside steps running under the egress filter ([inspection CA](../security/egress-policy.md#inspection-ca)) |

## Generator settings

Read by `cid app-run` / `cid app-server` from their own environment; a project CI/CD variable of the same name
overrides it for that project.

| Variable | Description |
| --- | --- |
| `CID_RUNNER_TAGS` | comma-separated runner tags of all jobs (GitLab), default `saas-linux-small-amd64`, empty = any runner ([runner tags](../app/server-gitlab.md#runner-tags)) |
| `CID_RUNNER_TAGS_<STAGE>` | runner tags of one stage, e.g. `CID_RUNNER_TAGS_DEPLOY` |
| `CID_AUTO_MERGE_AFTER` | auto-merge the CID MR after this delay (e.g. `24h`, `1d`), `0` disables |
| `CID_EGRESS_FILTER` | egress filter mode rendered into GitLab pipelines: `block` (default), `audit` or `off`; in the `app-run` env it is the default of `--egress-filter` |

Platform credentials (`GITHUB_APP_ID`, `GITLAB_SERVER`, ...) are listed in
[App: platform credentials](../app/index.md#platform-credentials). Commit author of `app-run`: `VCSAPP_AUTHOR_NAME`, `VCSAPP_AUTHOR_EMAIL`. Server-only variables (S3 cache, timeouts,
public URL) are listed in [GitLab server mode](../app/server-gitlab.md#environment-variables).
