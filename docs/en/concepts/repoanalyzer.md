# Module Detection (repoanalyzer)

CID needs no pipeline configuration because it finds out what a repository contains by itself.
[repoanalyzer](https://github.com/cidverse/repoanalyzer) scans the project directory and returns a list of
**modules**: the build systems, specifications, configs and deployments it found. Each module then gets the actions
whose [rules](rules.md) match it, see [Pipeline model](pipeline-model.md#modules).

```
repository files ──► repoanalyzer scanners ──► deduplicate ──► modules ──► rules ──► plan
```

`cid module list` prints the result for the current directory.

## Scanning

1. **File list**: all files of the project directory are collected once. `.git`, `.svn`, `.hg`, `node_modules` and
   `vendor` are always skipped; `.gitignore` and `.cidignore` files (in any directory, with negation) exclude more.
   Modules in a `testdata` directory are dropped.
2. **Scanners**: every scanner looks for its marker files in that list and creates one module per match, with the
   module directory being the directory of the marker file.
3. **Deduplication**: per directory only one build system module of the same category may exist, the most specific one
   wins. A `package.json` next to an `rspress.config.ts` is an `rspress` module, not `npm`; a Hugo site with a `go.mod`
   for Hugo modules is `hugo`, not `gomod`.

To keep a directory out of the pipeline, add it to `.cidignore` (same syntax as `.gitignore`).

## Module types

| Type (`MODULE_TYPE`) | What | Detected from |
| --- | --- | --- |
| `build_system` | something that is built, tested and released | see below |
| `spec` | API specifications (`openapi`, `asyncapi`) | `openapi.{yaml,json}`, `*.openapi.{yaml,json}`, `asyncapi.yml`, `*.asyncapi.{yaml,yml}` |
| `config` | CI / tooling configuration (`renovate`, `github-workflow`, `gitlab-ci`) | `renovate.json`, `.renovaterc.json`, `.github/workflows/*.yml`, `.gitlab-ci.yml` |
| `deployment` | deployment definitions (`deployment-dotenv`, `deployment-helmfile`) | `.env-<environment>` in the project root (with `DEPLOYMENT_TYPE`), `helmfile.yaml(.gotmpl)` |

### Build systems

| Build system (`MODULE_BUILD_SYSTEM`) | Marker file | Syntax (`MODULE_BUILD_SYSTEM_SYNTAX`) |
| --- | --- | --- |
| `gomod` | `go.mod` | |
| `gradle` | `build.gradle`, `build.gradle.kts` | `groovy`, `kotlin` |
| `maven` | `pom.xml` | |
| `npm` | `package.json` | |
| `rspress` | `rspress.config.{ts,js,mjs}` | |
| `quartz` | `quartz.config.ts` | |
| `hugo` | `hugo.{toml,yaml,yml,json}`, or `config.{toml,yaml,yml,json}` next to a `content/` directory | |
| `mkdocs` | `mkdocs.y(a)ml` | `mkdocs-techdocs` (with `catalog-info.yaml`) |
| `pyproject-poetry`, `pyproject-uv`, `setup.py`, `pipfile`, `python-requirements.txt` | `pyproject.toml` + `poetry.lock` / `uv.lock`, `setup.py`, `Pipfile`, `requirements.txt` | |
| `cargo` | `Cargo.toml` | |
| `dotnet` | `*.sln`, `*.slnx`, `*.csproj` | `sln`, `slnx`, `csproj` |
| `composer` | `composer.json` | |
| `helm` | `Chart.yaml` | |
| `ansible` | `playbook.y(a)ml`, `*-playbook.yaml` | |
| `container` | `Dockerfile`, `Containerfile`, `*.Dockerfile`, `*.Containerfile`, `*.sh` scripts calling `buildah from` | `containerfile`, `buildah-script` |
| `nix` | `flake.nix` | `flake` |

Whether CID has actions for a build system is listed in the [action catalog](../actions/index.md).

## Module data

Besides type and build system, a module carries:

| Field | Used for |
| --- | --- |
| Name / slug | step names and job keys (`go-build-<slug>`), artifact IDs |
| Language (`PROJECT_LANGUAGES`) | rules, e.g. `go`, `java`, `kotlin`, `typescript` |
| Dependencies | declared dependencies with version and scope |
| Repositories | external package / chart / image repositories the module pulls from (npm registries, Maven repositories, Helm repositories, ...). Their hosts are added to the step's [network allow list](../security/index.md#network-allow-lists) and replaced by [registry mirrors](../app/operator-config.md) |
| Submodules | nested build files, e.g. Gradle subprojects or Maven modules |
| Files | all project files, exposed as `MODULE_FILES` |

## How CID uses it

- **Planning**: `plan generate` evaluates every workflow action against every module; module-scoped actions create one
  step per matching module.
- **Rules**: module fields are the `MODULE_*` variables, the union over all modules the `PROJECT_*` variables
  ([Rules](rules.md#variables)).
- **Actions**: an action gets its module through the SDK (`ModuleExecutionContextV1`); container actions through
  `/v1/repoanalyzer/module` of the REST API.
- **App renders**: the generator runs the same scan on the cloned repository, so generated pipelines contain exactly
  the steps a local `cid plan generate` would produce.
