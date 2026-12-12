# Supply-Chain-Sicherheit

Release-Workflows erzeugen überprüfbare Artefakte ohne zusätzliche Projektkonfiguration.

| Fähigkeit | Wie | Doku |
| --- | --- | --- |
| Fixiertes Tooling | CID selbst wird mit Prüfung von Checksumme + GPG-Signatur installiert; Tool-Container sind per Digest fixiert; GitHub Actions sind per Commit-Hash fixiert | [Executables](../concepts/executables.md), [App](../app/index.md) |
| Build-Provenance | SLSA-v1-Provenance für jedes gespeicherte Binary | [Provenance](provenance.md) |
| SBOM | SBOMs von syft und Build-Plugins, zusammengeführt zu einer SPDX-3- / CycloneDX-SBOM pro Modul | [CID-SBOM](sbom.md) |
| Checksummen | `<asset>.sha256` und `SHA256SUMS` | [Signierung](signing.md#checksums) |
| Schlüssellose Signierung | eine mit Sigstore signierte Release-Attestation (Standard auf github.com / gitlab.com) | [Signierung](signing.md#sigstore-keyless) |
| GPG-Signierung | `.asc` für jedes Release-Asset (mit `GPG_PRIVATE_KEY`) | [Signierung](signing.md#gpg) |
| Maven-Veröffentlichungen | von CID signierte und veröffentlichte Bundles, sodass veröffentlichte Dateien den attestierten entsprechen | [Java-Actions](../actions/java.md#maven-bundle-sign) |
| Netzwerkkontrolle | Allowlists pro Step, Egress-Filter | [Sicherheit](../security/index.md) |

## Ablauf eines Releases {#release-flow}

```
build ──► binaries (+ provenance), maven bundles, plugin SBOMs
package ─► syft-sbom ─► sbom-merge ─► cid-<module>.spdx3.json / .cdx.json
          maven-bundle-sign ─► signed maven bundles
publish ─► checksum-artifacts ─► sign-artifacts (GPG)  ─┐
                               └► sigstore-sign (keyless)├─► github-release-publish / gitlab-release-publish
          changelog-generate ────────────────────────────┘
          gradle-publish / maven-publish (signed bundles)
```

Welche der beiden Signier-Actions läuft, beschreibt [Signiermethode wählen](signing.md#choosing-a-signing-method).
