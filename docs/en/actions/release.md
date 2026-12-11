# Release

Release actions run in the `publish` stage of the **release** workflow (tag push). They depend on every step of the
earlier stages. Signing, checksums and attestations are described in [Supply chain](../supply-chain/index.md).

## Release assets

The release publishers attach:

- binaries (`go-build`, `cargo-build`, executable jars),
- the CID SBOMs (`cid-<module>.spdx3.json`, `cid-<module>.cdx.json`),
- the signed Maven release bundle (`maven-release-bundle`),
- checksums (`<asset>.sha256`, `SHA256SUMS`),
- signatures (`.asc` with GPG, or the Sigstore release attestation `release.intoto.sigstore.json`),
- per-binary `<binary>.provenance.json`, only with GPG signing (with Sigstore they are merged into the release
  attestation).

Assets are named `<module>_<name>` when several modules produce the same file name,
otherwise the plain name.

## checksum-artifacts

| | |
| --- | --- |
| Runs when | release with a `gomod`, `cargo`, `gradle` or `maven` module |
| Input | `binary` |
| Output | `checksum` / `sha256` |

Writes `<asset>.sha256` per binary and an aggregated `SHA256SUMS` (module `root`).

## sign-artifacts

| | |
| --- | --- |
| Runs when | release of a signable project and `GPG_PRIVATE_KEY` set |
| Input | `binary`, `checksum`, `sbom` |
| Output | `signature` / `pgp` |

Signs every binary, provenance, CID SBOM and `SHA256SUMS` with OpenPGP and stores detached `.asc` signatures.

| Variable | Description |
| --- | --- |
| `GPG_PRIVATE_KEY` | OpenPGP private key (secret) |
| `GPG_PASSPHRASE` | key passphrase (secret) |

## sigstore-sign

| | |
| --- | --- |
| Runs when | release of a signable project on github.com / gitlab.com, `GPG_PRIVATE_KEY` not set, `CID_SIGSTORE_SIGN` not `false` |
| Input | `binary`, `sbom`, `maven-bundle` |
| Output | `signature` / `sigstore` |
| ID token | `SIGSTORE_ID_TOKEN` (audience `sigstore`, GitLab `id_tokens`; GitHub `id-token: write`) |
| Resources | `attestations` (GitHub `attestations: write`) |

Creates one SLSA provenance statement covering every release binary, CID SBOM and Maven Central Portal bundle (the zip
and every file in it, named by its repository path), signs it keyless with Sigstore using the job's OIDC identity, and
stores the bundle as `release.intoto.sigstore.json`. On github.com a second statement of the GitHub workflow build type
is signed for the same files and stored as GitHub artifact attestation (a failed upload fails the action). Signing records the repository and workflow in the public Rekor
transparency log; set `CID_SIGSTORE_SIGN=false` to opt out.

Details: [Provenance](../supply-chain/provenance.md#release-attestation).

## changelog-generate

| | |
| --- | --- |
| Runs when | release |
| Input | `report` / `malware-scan`, `signature` / `sigstore` (optional) |
| Output | `changelog` |

Generates release notes from the commits since the previous release. The default pattern parses
[Conventional Commits](https://www.conventionalcommits.org/) (`type(scope)!: subject`), groups them by type and
renders the templates `github.changelog`, `gitlab.changelog` and `discord.changelog`. When a
malware scanner such as [`virustotal-scan`](./scanning.md#virustotal-scan) ran, the templates get its
[reports](./scanning.md#malware-scan-reports) as `.MalwareScans` (per scanner `Scanner`, `ScannedAt`, `HasLinks` and
`Results`) and the default templates add a "Malware Scans" section. When [`sigstore-sign`](#sigstore-sign) signed the
release attestation (github.com / gitlab.com), the templates get `.Verification` (`Bundle`, `Repository`, `GitHub`,
`CertificateIdentityRegexp`, `CertificateOIDCIssuer`) and the default templates add a "Verify Release Assets" section:
`gh attestation verify` and `cosign verify-blob-attestation` on GitHub, `cosign verify-blob-attestation` on GitLab.
Projects can override the templates in `.cid/templates`.

Workflow action `config` keys: `templates`, `commit_pattern`, `title_maps`, `note_keywords`, `issue_prefix`,
`commit_limit` (default 1000).

## github-release-publish

| | |
| --- | --- |
| Runs when | release, `NCI_REPOSITORY_REMOTE` on `https://github.com/` |
| Env | `GITHUB_TOKEN` (required) |
| Resources | `releases` (GitHub `contents: write`) |

Creates a draft release for the tag, uploads all release assets, then publishes it. The body is the generated
`github.changelog`; without it GitHub generates the notes. Tags that are not a stable version are marked as
pre-release.

## gitlab-release-publish

| | |
| --- | --- |
| Runs when | release on GitLab (gitlab.com or self-hosted) |
| Env | `CI_JOB_TOKEN` (preferred), `GITLAB_TOKEN` (personal access token) or `GITLAB_BOT_TOKEN` (project bot) |

Uploads every release asset to the project's generic package registry (one package per module, version = release) and
creates a release for the tag with links to the package files and the generated `gitlab.changelog` as description.
