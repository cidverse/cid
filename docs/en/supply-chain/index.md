# Supply Chain Security

Release workflows produce verifiable artifacts without extra project configuration.

| Capability | How | Docs |
| --- | --- | --- |
| Pinned tooling | CID itself is installed with checksum + GPG verification; tool containers are digest-pinned; GitHub Actions are pinned by commit hash | [Executables](../concepts/executables.md), [App](../app/index.md) |
| Build provenance | SLSA v1 provenance for every stored binary | [Provenance](provenance.md) |
| SBOM | syft + build plugin SBOMs merged into one SPDX 3 / CycloneDX SBOM per module | [CID SBOM](sbom.md) |
| Checksums | `<asset>.sha256` and `SHA256SUMS` | [Signing](signing.md#checksums) |
| Keyless signing | one Sigstore-signed release attestation (default on github.com / gitlab.com) | [Signing](signing.md#sigstore-keyless) |
| GPG signing | `.asc` for every release asset (with `GPG_PRIVATE_KEY`) | [Signing](signing.md#gpg) |
| Maven publications | bundles signed and published by CID, so published files equal attested files | [Java actions](../actions/java.md#maven-bundle-sign) |
| Network control | per-step allow lists, egress filter | [Security](../security/index.md) |

## Release flow

```
build ──► binaries (+ provenance), maven bundles, plugin SBOMs
package ─► syft-sbom ─► sbom-merge ─► cid-<module>.spdx3.json / .cdx.json
          maven-bundle-sign ─► signed maven bundles
publish ─► checksum-artifacts ─► sign-artifacts (GPG)  ─┐
                               └► sigstore-sign (keyless)├─► github-release-publish / gitlab-release-publish
          changelog-generate ────────────────────────────┘
          gradle-publish / maven-publish (signed bundles)
```

Which of the two signing actions runs is described in [Choosing a signing method](signing.md#choosing-a-signing-method).
