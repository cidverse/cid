# SBOM

SBOMs are generated in the `package` stage of release workflows for modules of the build systems `gomod`, `gradle`,
`maven`, `npm`, `cargo`, `pyproject-poetry`, `pyproject-uv` and `dotnet`. The full design is
in [CID SBOM](../supply-chain/sbom.md).

## syft-sbom

| | |
| --- | --- |
| Stage | package (release) |
| Tools | `syft` (>= 1.46.0) |
| Output | `sbom` / `syft-json` |

Scans the module directory with syft and stores syft's own JSON format (it keeps metadata syft's CycloneDX encoder
drops). It is a CI artifact only, input of `sbom-merge`.

## sbom-merge

| | |
| --- | --- |
| Stage | package (release) |
| Input | `sbom` (CycloneDX from build plugins, `syft-json`), `binary`, `maven-bundle` |
| Output | `cid-<module>.spdx3.json` (SPDX 3.0.1), `cid-<module>.cdx.json` (CycloneDX 1.6) |
| Env | `CID_SBOM_SUPPLIER` |

Merges every SBOM of the module into the **CID SBOM**:

- packages are identified by normalized purl; conflicting hashes or repository URLs fail the merge,
- each package records which tool reported it,
- the module's released binaries / bundle files are the SPDX subjects,
- CI tooling and compile-only dependencies are marked build-time; CID and every container image / executable from the
  audit logs of the consumed steps are listed as build tools.

`CID_SBOM_SUPPLIER` sets the supplier organization; default is the project (`NCI_PROJECT_PATH` /
`NCI_REPOSITORY_URL`). Only the `cid-*` SBOMs are released, signed and attested; tool SBOMs stay CI artifacts.
