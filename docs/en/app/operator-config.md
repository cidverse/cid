# Operator Configuration (`--config`)

`cid app-run`, `cid app-server`, `cid plan generate` and `cid plan execute` accept `--config <file>`, a YAML file
controlled by whoever runs cid. Unlike a project's `cid.yml` or CI/CD variables, projects can't override it, and there
are no environment variables for it. Unknown keys and invalid values fail at startup.

```bash
cid app-run -c all --config /etc/cid/config.yaml
cid app-server --config /etc/cid/config.yaml
cid plan generate --config cid-config.yaml
cid plan execute --step <slug> --config cid-config.yaml
```

`plan execute` only uses the file when it generates the plan itself (no `--state-file` / `--state-wf-name` /
`--plan-env`). A stored plan already contains the settings it was rendered with, so generated pipelines need no config
file at runtime.

## Registry mirrors

```yaml
mirrors:
  maven:                { url: https://nexus.corp/repository/maven-public/ }
  gradle-plugins:       { url: https://nexus.corp/repository/gradle-plugins/ }
  gradle-distributions: { url: https://nexus.corp/repository/gradle-distributions/ }
  npm:
    url: https://nexus.corp/repository/npm/
    credentials: { username: NEXUS_USER, password: NEXUS_TOKEN } # names of CI variables, never values
  pypi:                 { url: https://nexus.corp/repository/pypi/simple/ }
  go:                   { url: https://nexus.corp/repository/go/ }
  go-sumdb:             { url: https://nexus.corp/repository/gosum/ }
  cargo:                { url: https://nexus.corp/repository/cargo/ }
  nuget:                { url: https://nexus.corp/repository/nuget/v3/index.json }
  trivy-db:             { url: https://registry.corp:5000/aquasecurity }
  cid:                  { url: https://nexus.corp/repository/cid-releases/ }
```

Every type is optional. Validation:

- the type must be one of the types below;
- `url` must be an absolute `http` / `https` URL without credentials, query or fragment;
- `credentials.password` is required when `credentials` is set, and both fields must be variable names
  (`[A-Za-z_][A-Za-z0-9_]*`).

A mirror **replaces** its upstream registry:

- **Plan time**:
  - Action network entries of the upstream registry are removed, and the mirror's host:port is added.
  - The mirror keeps the access level of the entries it replaces. For example, a read-only registry gives a read-only
    mirror (same HTTP methods, any path).
  - Module repositories with the same hosts (e.g. the Go proxy, Maven Central) are removed as well.
  - The harden-runner / egress allow lists therefore no longer contain the upstream registry.
  - The mirrors a step uses are stored in the plan. Steps that use no mirrored registry are unchanged.
- **Runtime**: CID configures the tools of the step through environment variables, and the maven / gradle / cargo /
  dotnet actions add generated configuration files (see the table).
  - Generated files are written to the step's temp dir and named `cid-mirror.*`.
  - The mirror environment overrides project variables of the same name, e.g. a `GOPROXY` CI variable.

| Type | Mirror (repository kind) | Upstream hosts replaced | Tool configuration |
| --- | --- | --- | --- |
| `maven` | Maven 2 repository (proxy / group) | repo.maven.apache.org, repo1.maven.org | Maven: `--global-settings` with a `mirrorOf *` mirror, wrapper via `MVNW_REPOURL`. Gradle: init script that points every remote maven repository at the mirror. See below. |
| `gradle-plugins` | Maven 2 proxy of `https://plugins.gradle.org/m2/` | plugins.gradle.org, plugins-artifacts.gradle.org | Gradle init script: plugin portal repositories, incl. the implicit one |
| `gradle-distributions` | Raw proxy of `https://services.gradle.org/distributions/` | services.gradle.org, downloads.gradle.org | wrapper copy whose `distributionUrl` points at the mirror. See below. |
| `npm` | npm registry | registry.npmjs.org, registry.yarnpkg.com | `NPM_CONFIG_REGISTRY`, `YARN_REGISTRY` (yarn 1), `YARN_NPM_REGISTRY_SERVER` (yarn berry) |
| `pypi` | PyPI proxy, URL of the simple API | pypi.org, files.pythonhosted.org | `PIP_INDEX_URL`, `UV_DEFAULT_INDEX` |
| `go` | Go module proxy | proxy.golang.org, storage.googleapis.com | `GOPROXY` (without `direct` fallback) |
| `go-sumdb` | Proxy of `https://sum.golang.org` | sum.golang.org | `GOSUMDB=sum.golang.org <url>`; checksums are still verified against the sum.golang.org key |
| `cargo` | Cargo sparse registry proxy | crates.io, index.crates.io, static.crates.io | `cargo --config <file>`: `source.crates-io.replace-with` a sparse registry `cid-mirror` |
| `nuget` | NuGet v3 feed, URL of `index.json` | api.nuget.org | `dotnet restore --configfile <file>`: the mirror is the only package source |
| `trivy-db` | OCI registry prefix that holds `trivy-db`, `trivy-java-db`, `trivy-checks` | mirror.gcr.io | `TRIVY_DB_REPOSITORY`, `TRIVY_JAVA_DB_REPOSITORY`, `TRIVY_CHECKS_BUNDLE_REPOSITORY` (`<url host/path>/trivy-db` etc.) |
| `cid` | Raw proxy of `https://github.com/cidverse/cid/releases/download/` | objects.githubusercontent.com, release-assets.githubusercontent.com (workflow allow list) | download base of the generated install script (`.cid/scripts/install.sh`, inlined by `app-server`). See below. |
| `cid-oci` | OCI registry prefix holding the CID OCI artifacts (currently the container images) (e.g. `https://registry.example.com/cidverse`) | ghcr.io, pkg-containers.githubusercontent.com (workflow allow list) | the `ghcr.io/cidverse` prefix of the catalog's container executables is replaced at runtime. See below. |

Notes:

- **maven**: every remote repository is redirected, not only Maven Central, so the mirror must serve them all (e.g. a
  group repository). User settings such as deploy credentials still apply; publishing repositories are not changed.
- **gradle-distributions**: projects whose `distributionUrl` is not on gradle.org keep it. The wrapper still checks
  `distributionSha256Sum`; wrapper verification uses the checksums bundled with CID, then the mirror's `.sha256` files.
- **cid**: only used by `cid app-run` / `cid app-server`, it is rendered into the install script of the generated
  pipelines. The mirror serves the GitHub release layout: `<url>/v<version>/linux_amd64` and `.asc`. The checksum and
  GPG signature are still verified, so the mirror does not need to be trusted. github.com stays in the allow list
  (GitHub platform host), only the release download hosts are replaced.
- **cid-oci**: the container executables of the catalog (`ghcr.io/cidverse/<name>`) are pulled from
  `<url host/path>/<name>`, with the same digest, so the mirror must serve the images unchanged. Without a mirror, jobs on
  gitlab.com (`CI_SERVER_HOST`) pull from `registry.gitlab.com/cidverse/container-images` to stay on the platform; all
  other jobs use ghcr.io. A configured mirror is the only source. Images are pulled anonymously, credentials are not
  supported. ghcr.io leaves the workflow allow list, so steps that pull other ghcr.io images must declare it themselves.

### Credentials

`credentials.username` / `credentials.password` name CI variables. Their values are read from the job environment at
runtime and never enter the plan or the generated workflows. The variables are added to the step's environment as
secrets (GitHub jobs get `${{ secrets.NAME }}`, GitLab jobs inherit their variables) and [redacted](../security/redaction.md)
from the logs. If a variable is not set, the mirror is used without authentication and a warning is logged.

| Type | With username | Without username (token) |
| --- | --- | --- |
| `maven` | Maven: server credentials `${env.NAME}`; Maven wrapper: `MVNW_USERNAME` / `MVNW_PASSWORD` (username `token` without one). Gradle: `PasswordCredentials` from `System.getenv` | `Authorization: Bearer <token>` |
| `gradle-plugins` | as `maven` (Gradle) | as `maven` (Gradle) |
| `gradle-distributions` | Wrapper system properties `gradle.wrapperUser` / `gradle.wrapperPassword`, written to a `gradle.properties` (mode 0600) in the step's temp dir: the wrapper only reads credentials from system properties. CID's checksum lookup uses the same values. | username `token` |
| `npm` | `_auth` in a generated `NPM_CONFIG_USERCONFIG` (the value comes from `CID_MIRROR_NPM_AUTH`, so the file holds no secret), `YARN_NPM_AUTH_IDENT` | `_authToken`, `YARN_NPM_AUTH_TOKEN` |
| `pypi`, `go`, `go-sumdb` | in the URL (`https://user:password@...`) | username `token` |
| `cargo` | `CARGO_REGISTRIES_CID_MIRROR_TOKEN=Basic <base64>` | the token as-is |
| `nuget` | `%NAME%` in the generated config | username `cid` (NuGet requires one) |
| `trivy-db` | `TRIVY_USERNAME` / `TRIVY_PASSWORD` | `TRIVY_PASSWORD` only |
| `cid` | `curl` basic auth from a temporary config file (mode 0600), not on the command line. GitHub passes the variables to the `Prepare Tooling` step. | username `token` |
| `cid-oci` | not supported | not supported |

### Container actions

Container actions get the mirror environment (`GOPROXY`, `NPM_CONFIG_REGISTRY`, ...) in the container. They also see
the step's mirrors in the `mirrors` field of the action config (`GET /v1/job/config`, `ActionConfig` in
`pkg/core/restapi/openapi.yaml`). Credentials there are variable names only.

### Limitations

- **Poetry** can only change its package sources in `pyproject.toml`, so poetry steps keep using pypi.org (their PyPI
  hosts are not tagged).
- **Lockfiles with absolute URLs**: npm rewrites `registry.npmjs.org` URLs from `package-lock.json` to the configured
  registry. Yarn 1 and uv lockfiles keep their recorded URLs.
- **Gradle**: configure `maven` and `gradle-plugins` together. The plugin portal redirects some downloads to Maven
  Central, which is blocked once `maven` is mirrored.
- **NuGet**: `--configfile` replaces the project's `nuget.config`, so additional sources there are ignored.
- **Not mirrored yet**: Helm / OCI registries, Ansible Galaxy, container images outside the CID catalog, and the GPG key
  lookup of the install script (keyserver.ubuntu.com).

### Caching (`app-server`)

The settings fingerprint is part of the pipeline cache key (`<cid-version>+<fingerprint>/...`), so changing the
config file does not serve pipelines rendered with the old mirrors.
