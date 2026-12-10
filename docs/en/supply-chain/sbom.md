# CID SBOM

Every release contains one SBOM per module, the **CID SBOM**:

| File | Format | Use |
| --- | --- | --- |
| `cid-<module>.spdx3.json` | SPDX 3.0.1 | the complete document |
| `cid-<module>.cdx.json` | CycloneDX 1.6 | export for tools that don't read SPDX 3, standard fields only |

Both are release assets, signed and part of the [release attestation](provenance.md#release-attestation). There is no
SPDX 2.x release asset.

## Why a merged SBOM

A module usually gets several SBOMs: `syft-sbom` scans the module directory, and build plugins (cyclonedx-maven,
cyclonedx-gradle, Spring Boot) describe what the build resolved. They overlap but disagree in detail: syft sees files on
disk, the build plugins know exact versions, scopes and the dependency tree. `sbom-merge` combines them into one
document and records which tool reported what.

```
build plugins (CycloneDX) ─┐
syft-sbom (syft-json) ─────┼─► sbom-merge ─► cid-<module>.spdx3.json + cid-<module>.cdx.json
binaries, maven bundles ───┘   (package stage, release workflows)
```

The tool SBOMs stay CI artifacts in `.dist/`; their content is fully contained in the CID SBOM, which records their
SHA-256 as inputs. syft's native format is used instead of its CycloneDX output because the CycloneDX encoder drops
metadata (e.g. the commit a GitHub Action is pinned to). See [SBOM actions](../actions/sbom.md) for when the steps run.

## What's in it

| Content | How |
| --- | --- |
| Root package | the module; for Maven / Gradle the published coordinate from the bundle's pom |
| Packages | every package any input reported, identified by normalized purl; all purl spellings are kept |
| Files | file components (e.g. workflows, jars) with paths relative to the module, never runner paths |
| Subjects | the module's released binaries and Maven bundle files, named like the [release attestation](provenance.md#release-attestation) subjects, with SHA-256; a released file verifies against both by digest |
| Licenses | every license an input states, with the tools that stated it; the root also gets the licenses of the published pom; packages without one get an explicit "no assertion" |
| Copyright | carried over from the inputs; the root gets the copyright lines of the module's license file |
| Hashes | carried over; GitHub Actions get the commit they are pinned to; the root gets the SHA-256 of its primary published file |
| Supplier | carried over; the root is supplied by `CID_SBOM_SUPPLIER`, otherwise by the project; GitHub Actions by their owner, Maven packages by their groupId. No network lookups. |
| Build-time packages | GitHub Actions, wrapper jars, files below `.github/` and `*/wrapper/`, and dependencies not in the published pom's runtime scope (Gradle `compileOnly`, Maven `provided` / `test`) |
| Build tools | CID itself and every container image (by digest) and host executable (by SHA-256) that ran in the steps producing the release inputs, transitively, from the step [audit logs](../concepts/artifacts.md#audit-log). The release attestation lists the same tools. |
| Dependencies | the union of all inputs' dependency edges; packages nothing leads to are linked from the root as an inferred relationship |
| Evidence | per input and package: the technique (manifest or binary analysis) and, only if the input reports one, a confidence |
| Creation time | the commit time (`NCI_COMMIT_TIMESTAMP`), so the SBOM of a commit is reproducible byte for byte |

Build tools only cover the jobs whose output reaches the release; test, lint and scan jobs are not listed. The records
come from each job's own state, so a tool that compromised its job could have altered them.

## Merge rules

- **Conflicts fail the release**: the same package with different hashes for one algorithm (a different artifact than
  the build resolved, or tampering) or with different repository URLs (dependency confusion). A repository reported by
  only one input is no conflict.
- **Build plugins win** over scanners for single values (name, version, type, purl spelling).
- **Everything else is merged**: hashes, CPEs, licenses, properties and dependency edges are combined; conflicting
  licenses are all kept.
- Earlier CID SBOMs (`cid-*`) are never merged again.

## SPDX 3 document

| What | SPDX 3 |
| --- | --- |
| Source tools | `Tool` elements, plus CID itself; `createdBy` is the `SoftwareAgent` CID |
| Which tools reported a package | the package's `creationInfo.createdUsing` |
| Which tools stated a license / dependency | the relationship's own `creationInfo.createdUsing` |
| Input documents | `software_File` (purpose `bom`, SHA-256) as `hasInput` of a `build_Build` (build type `https://cidverse.github.io/cid/sbom-merge/v1`) |
| Subjects | `software_File` with SHA-256 as `hasDistributionArtifact` of the root; a Maven bundle `contains` its files |
| Build-time packages and tools | `LifecycleScopedRelationship` with scope `build` (`usesTool`, `contains`, `dependsOn`) |
| Inferred root links | `contains` with `completeness: noAssertion` |
| CycloneDX properties | `extension_CdxPropertiesExtension` |

Per-tool evidence uses an extension in the namespace `https://cidverse.github.io/cid/spdx/v1#`, one per input that
reported the package (`confidence`, `detail` and `scope` only when known):

```json
{
  "type": "https://cidverse.github.io/cid/spdx/v1#SourceEvidence",
  "https://cidverse.github.io/cid/spdx/v1#input": "<spdxId of the input document>",
  "https://cidverse.github.io/cid/spdx/v1#tool": ["<spdxId of the tool>"],
  "https://cidverse.github.io/cid/spdx/v1#technique": "manifest-analysis",
  "https://cidverse.github.io/cid/spdx/v1#confidence": 0.9,
  "https://cidverse.github.io/cid/spdx/v1#detail": "java-pom-cataloger",
  "https://cidverse.github.io/cid/spdx/v1#scope": "required"
}
```

Element ids are stable: `urn:cid:sbom:<project path>:<module>:<version or commit>:<kind>/<key>`.

## CycloneDX export

Only fields defined by CycloneDX 1.6, **no `properties`**:

| Written | Only in SPDX 3 |
| --- | --- |
| tools, module (`metadata.component`), timestamp | input documents and their hashes |
| components: type, group, name, version, purl, description, first CPE, supplier, scope (`excluded` for build-time), hashes, external references | other purl spellings, further CPEs, input properties |
| licenses: ids / names, or the first expression if there are none | further expressions, which tools stated a license |
| `evidence.identity` per input (`methods` only with a reported confidence) | technique / detail without a confidence |
| dependencies | inferred root links, subjects |

## Limitations

- Generated documents are not yet validated against the SPDX 3 / CycloneDX schemas in CI.
- Third-party SPDX 3 SBOMs are not accepted as input.
- The CID SBOM is not scanned for vulnerabilities yet.
