# Artifacts and State

## Layout

Every step writes to its own directory:

```
.dist/
  <step-slug>/
    state.json                          # step state: artifacts, audit log, consumed inputs
    egress.json                         # traffic summary, only when run under the egress filter
    <type>/[<format>/]<file>            # stored artifacts
```

- Uploads (`ArtifactUploadV1`) are stored as `.dist/<step-slug>/<type>[/<format>]/<basename>`.
- The artifact ID is `<module>|<type>|<uploaded-file-path>`; `Artifact.Name` is the base file name. The path has no
  module segment, so one step uploading the same file name for two modules overwrites it.
- `state.json` is the source of truth for artifact lookup. In CI only `.dist/<step-slug>/` moves between jobs; a job
  merges the states of all downloaded input directories.

## Passing artifacts between jobs

The dependency graph comes from artifact types (see [Pipeline model](pipeline-model.md#dependencies)):

| Platform | Producer | Consumer |
| --- | --- | --- |
| GitHub Actions | `Upload Outputs` uploads `.dist/<slug>/` as `<slug>-<run-id>` (1 day retention) | one `Download Inputs > <producer>` step per input step |
| GitLab CI | `artifacts: paths: [.dist/<slug>/]` (expires in 1 day) | `dependencies:` lists the input jobs |

Adding an `input.artifacts` entry to an action creates a real job dependency **and** an artifact download. Only declare
input types that a producer actually outputs.

## Artifact types

| Type | Formats | Produced by |
| --- | --- | --- |
| `binary` | – (go / cargo), `jar` (executable jars) | `go-build`, `cargo-build`, `gradle-build`, `maven-build` |
| `crate` | – | `cargo-build` |
| `helm-chart` | `tgz` | `helm-build` |
| `docs` | `tar` | `hugo-build`, `rspress-build` |
| `pages` | `tar` | `github-pages-publish`, `gitlab-pages-publish` |
| `report` | `junit`, `cobertura`, `jacoco`, `go-coverage`, `trx`, `sarif`, `gl-codequality` | test, lint and scan actions |
| `sbom` | `cyclonedx-json`, `spdx-json` (SPDX 2.3 / 3.0.1), `syft-json` | `syft-sbom`, `gradle-build`, `maven-build`, `sbom-merge` |
| `attestation` | `provenance` | every stored `binary` (`<binary>.provenance.json`) |
| `checksum` | `sha256` | `checksum-artifacts` |
| `signature` | `pgp`, `sigstore` | `sign-artifacts`, `sigstore-sign` |
| `maven-bundle` | `zip` | `gradle-build`, `maven-build` (Maven Central Portal bundles) |
| `maven-release-bundle` | `zip` | `maven-bundle-sign` (signed bundle, release asset) |
| `changelog` | – | `changelog-generate` |

## Reports in the CI UI

Reports are handled when they are stored:

- **GitHub**: SARIF 2.1.0 reports are uploaded to the code scanning API with `GITHUB_TOKEN` (actions with the
  `security-events` resource get `security-events: write`).
- **GitLab**: SARIF reports are converted with `gitlab-sarif-converter` into a `gl-codequality` report (the generator
  adds the converter to every SARIF producing step). `junit`, `jacoco` / `cobertura` and `gl-codequality`
  reports are attached as job `reports:`, and a coverage regex (`Test-Coverage:(\d+\.\d+)%`) is set for coverage
  producers.

## Audit log

Every step state records what ran: the action (with its digest-pinned image for container actions), the executables
and container images used, and for host executables their digest. Each step state also carries the audit logs of its
input steps (`consumed_audit_events`), transitively. [SBOM merging](../supply-chain/sbom.md) and the
[release attestation](../supply-chain/provenance.md) use this to list the build tools.
