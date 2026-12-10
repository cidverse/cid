# Executables

Actions don't call tools directly. They request an executable by name and version constraint (`access.executables`,
e.g. `go`, `helm`, `trivy`), and CID picks a **candidate** that satisfies it.

## Candidate types

| Type | Source |
| --- | --- |
| `exec` | binaries on the host: the `localtools` rules of the config (`PATH` lookup), plus `cid executables update` |
| `container` | container images, run with `docker` / `podman` (project directory mounted, caches and certificates as volumes) |
| `nix-store` | binaries in the Nix store of the current system |
| `nix-shell` | packages from nixpkgs, run through `nix-shell` |

Which types may be used is controlled by `command-execution-types` in the [configuration](../configuration/project-config.md)
(default: `exec`, `container`, `nix-store`). `cid x --types ...` overrides it for one command.

## Where candidates come from

1. **Builtin catalog**: embedded in CID, lists container images (mostly `ghcr.io/cidverse/<tool>`) with version and
   **digest**, so executions are pinned.
2. **Remote catalogs**: registries added with `cid catalog add` (see [CLI](../cli/index.md#catalog)), cached in
   `$XDG_CONFIG_HOME/cid/repo.d/`.
3. **Discovery cache**: `cid executables update` scans the host (Nix store, nix-shell, `PATH`, container packages) and
   writes `$XDG_STATE_HOME/cid/executable-lock.json`. `cid executables clear` removes it.
4. **Project / default config**: `localtools` path rules (e.g. `docker`, `podman`).

`cid executables list` shows all candidates.

## Selection

For each requested executable CID filters candidates by name, allowed type and version constraint, and prefers the
highest version. At plan time unresolvable constraints are only logged: the step can still run if a matching tool is
available on the runner. `cid plan generate --pin` writes the exact selected versions into the plan (`= <version>`).

## Container execution

Container candidates run with:

- the project directory mounted as the working directory,
- tool caches declared by the package (e.g. poetry virtualenvs) as volumes,
- CA certificates (`CID_CERT_MOUNT_DIR` copies them for docker-in-docker setups) and, under the egress filter, the
  inspection CA,
- the mirror environment of the step (`GOPROXY`, `NPM_CONFIG_REGISTRY`, ...) when [mirrors](../app/operator-config.md)
  are configured.

The image digest and reference are written to the step's audit log, which feeds the SBOM build tools and the release
attestation.

## JVM build wrappers

Gradle and Maven wrappers are not executed as `gradlew` / `mvnw`. CID runs them with the selected `java` executable
(`java ... GradleWrapperMain` / `MavenWrapperMain`), so they work with the JDK container candidate.
