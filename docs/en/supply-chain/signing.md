# Signing and Checksums

## Checksums

`checksum-artifacts` runs in release workflows of projects with a `gomod`, `cargo`, `gradle` or `maven` module of role `application` (libraries produce no binaries). It
writes:

- `<asset>.sha256` per binary,
- `SHA256SUMS` with all binaries (module `root`).

Java library-only projects get the step too; it finds no binary and skips.

```bash
sha256sum -c SHA256SUMS --ignore-missing
```

## Choosing a signing method

Signing runs in release workflows of projects with binaries or SBOMs (application and library modules of every build system `syft-sbom` supports), so no
SBOM is released unsigned. At most one of the two signing actions is planned:

| Condition (plan time) | Signing |
| --- | --- |
| `GPG_PRIVATE_KEY` set | `sign-artifacts` (GPG) |
| otherwise, on github.com / gitlab.com and `CID_SIGSTORE_SIGN != "false"` | `sigstore-sign` (keyless) |
| otherwise | none |

The decision is a plan-time rule, so with GPG configured the key never reaches the Sigstore job and vice versa.

## Sigstore (keyless)

`sigstore-sign` creates **one** release attestation, `release.intoto.sigstore.json`:

- an in-toto SLSA statement with every release binary, CID SBOM and Maven Central Portal bundle (the zip and every file
  in it) as subject, with the per-binary provenance merged in,
- signed as DSSE with the CI job's OIDC identity (GitLab: job `id_tokens` with audience `sigstore`, rendered from
  `access.idTokens`; GitHub: `id-token: write`),
- recorded in the public Rekor transparency log (this exposes repository and workflow names; opt out with
  `CID_SIGSTORE_SIGN=false`),
- on github.com accompanied by a GitHub artifact attestation of the same files (separate statement of the GitHub
  workflow build type, `attestations: write`).

The per-binary `.provenance.json` files are not published in this mode. Verification commands (cosign,
`gh attestation verify`) are in [Provenance](provenance.md#release-attestation).

Maven publications are signed per file (`.sigstore.json`) by `maven-bundle-sign` (bundles) / `maven-publish`, see
[Provenance: Java libraries](provenance.md#java-libraries-maven--gradle).

## GPG

`sign-artifacts` signs, with `GPG_PRIVATE_KEY` / `GPG_PASSPHRASE`, every:

- binary and its `<binary>.provenance.json`,
- CID SBOM,
- `SHA256SUMS`,

and stores detached `<file>.asc` signatures, which the release publishers attach.

```bash
gpg --verify linux_amd64.asc linux_amd64
```

Maven publications use their own key (`MAVEN_GPG_SIGN_PRIVATEKEY`), see [Java actions](../actions/java.md#maven-bundle-sign).
