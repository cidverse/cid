# SBOM

SBOMs werden in der Stage `package` von Release-Workflows für Module der Build-Systeme `gomod`, `gradle`, `maven`,
`npm`, `cargo`, `pyproject-poetry`, `pyproject-uv` und `dotnet` erzeugt. Das vollständige Design steht unter
[CID-SBOM](../supply-chain/sbom.md).

## syft-sbom {#syft-sbom}

| | |
| --- | --- |
| Stage | package (release) |
| Tools | `syft` (>= 1.46.0) |
| Output | `sbom` / `syft-json` |

Scannt das Modulverzeichnis mit syft und speichert das eigene JSON-Format von syft (es behält Metadaten, die der
CycloneDX-Encoder von syft verwirft). Es ist nur ein CI-Artefakt, Input von `sbom-merge`.

## sbom-merge {#sbom-merge}

| | |
| --- | --- |
| Stage | package (release) |
| Input | `sbom` (CycloneDX aus Build-Plugins, `syft-json`), `binary`, `maven-bundle` |
| Output | `cid-<module>.spdx3.json` (SPDX 3.0.1), `cid-<module>.cdx.json` (CycloneDX 1.6) |
| Env | `CID_SBOM_SUPPLIER` |

Führt jede SBOM des Moduls zur **CID-SBOM** zusammen:

- Pakete werden über die normalisierte purl identifiziert; widersprüchliche Hashes oder Repository-URLs lassen das
  Zusammenführen fehlschlagen,
- jedes Paket hält fest, welches Tool es gemeldet hat,
- die veröffentlichten Binaries / Bundle-Dateien des Moduls sind die SPDX-Subjects,
- CI-Tooling und reine Compile-Abhängigkeiten werden als Build-Zeit markiert; CID und jedes Container-Image /
  Executable aus den Audit-Logs der konsumierten Steps werden als Build-Tools aufgeführt.

`CID_SBOM_SUPPLIER` setzt die Supplier-Organisation; Standard ist das Projekt (`NCI_PROJECT_PATH` /
`NCI_REPOSITORY_URL`). Nur die `cid-*`-SBOMs werden veröffentlicht, signiert und attestiert; Tool-SBOMs bleiben
CI-Artefakte.
