# Release

Release-Actions laufen in der Stage `publish` des **Release**-Workflows (Tag-Push). Sie hängen von jedem Step der
früheren Stages ab. Signierung, Checksummen und Attestations sind unter [Supply Chain](../supply-chain/index.md)
beschrieben.

## Release-Assets {#release-assets}

Die Release-Publisher hängen an:

- Binaries (`go-build`, `cargo-build`, ausführbare Jars),
- die CID-SBOMs (`cid-<module>.spdx3.json`, `cid-<module>.cdx.json`),
- das signierte Maven-Release-Bundle (`maven-release-bundle`),
- Checksummen (`<asset>.sha256`, `SHA256SUMS`),
- Signaturen (`.asc` mit GPG oder die Sigstore-Release-Attestation `release.intoto.sigstore.json`),
- `<binary>.provenance.json` pro Binary, nur bei GPG-Signierung (mit Sigstore werden sie in die Release-Attestation
  übernommen).

Assets heißen `<module>_<name>`, wenn mehrere Module denselben Dateinamen erzeugen, sonst tragen sie den einfachen
Namen.

## checksum-artifacts {#checksum-artifacts}

| | |
| --- | --- |
| Läuft, wenn | Release mit einem `gomod`-, `cargo`-, `gradle`- oder `maven`-Modul |
| Input | `binary` |
| Output | `checksum` / `sha256` |

Schreibt `<asset>.sha256` pro Binary und eine zusammengefasste `SHA256SUMS` (Modul `root`).

## sign-artifacts {#sign-artifacts}

| | |
| --- | --- |
| Läuft, wenn | Release eines signierbaren Projekts und `GPG_PRIVATE_KEY` gesetzt |
| Input | `binary`, `checksum`, `sbom` |
| Output | `signature` / `pgp` |

Signiert jedes Binary, jede Provenance, jede CID-SBOM und `SHA256SUMS` mit OpenPGP und speichert abgetrennte
`.asc`-Signaturen.

| Variable | Beschreibung |
| --- | --- |
| `GPG_PRIVATE_KEY` | privater OpenPGP-Schlüssel (Secret) |
| `GPG_PASSPHRASE` | Passphrase des Schlüssels (Secret) |

## sigstore-sign {#sigstore-sign}

| | |
| --- | --- |
| Läuft, wenn | Release eines signierbaren Projekts auf github.com / gitlab.com, `GPG_PRIVATE_KEY` nicht gesetzt, `CID_SIGSTORE_SIGN` nicht `false` |
| Input | `binary`, `sbom`, `maven-bundle` |
| Output | `signature` / `sigstore` |
| ID-Token | `SIGSTORE_ID_TOKEN` (Audience `sigstore`, GitLab `id_tokens`; GitHub `id-token: write`) |
| Ressourcen | `attestations` (GitHub `attestations: write`) |

Erstellt ein SLSA-Provenance-Statement, das jedes Release-Binary, jede CID-SBOM und jedes Maven-Central-Portal-Bundle
abdeckt (das Zip und jede enthaltene Datei, benannt nach ihrem Repository-Pfad), signiert es schlüssellos mit Sigstore
über die OIDC-Identität des Jobs und speichert das Bundle als `release.intoto.sigstore.json`. Auf github.com wird
für dieselben Dateien außerdem ein zweites Statement mit dem Build-Typ von GitHub-Workflows signiert und als GitHub
Artifact Attestation gespeichert (ein fehlgeschlagener Upload lässt die Action fehlschlagen). Die
Signierung hält Repository und Workflow im öffentlichen Rekor-Transparenzlog fest; setze `CID_SIGSTORE_SIGN=false`, um
das abzuschalten.

Details: [Provenance](../supply-chain/provenance.md#release-attestation).

## changelog-generate {#changelog-generate}

| | |
| --- | --- |
| Läuft, wenn | Release |
| Input | `report` / `malware-scan`, `signature` / `sigstore` (optional) |
| Output | `changelog` |

Erzeugt Release Notes aus den Commits seit dem vorherigen Release. Das Standardmuster parst
[Conventional Commits](https://www.conventionalcommits.org/) (`type(scope)!: subject`), gruppiert sie nach Typ und
rendert die Templates `github.changelog`, `gitlab.changelog` und `discord.changelog`. Wenn
ein Malware-Scanner wie [`virustotal-scan`](./scanning.md#virustotal-scan) gelaufen ist, erhalten die Templates dessen
[Reports](./scanning.md#malware-scan-reports) als `.MalwareScans` (pro Scanner `Scanner`, `ScannedAt`, `HasLinks` und
`Results`), und die Standard-Templates fügen einen Abschnitt „Malware Scans“ hinzu. Wenn
[`sigstore-sign`](#sigstore-sign) die Release-Attestation signiert hat (github.com / gitlab.com), erhalten die Templates
`.Verification` (`Bundle`, `Repository`, `GitHub`, `CertificateIdentityRegexp`, `CertificateOIDCIssuer`), und die
Standard-Templates fügen einen Abschnitt „Verify Release Assets“ hinzu: `gh attestation verify` und
`cosign verify-blob-attestation` auf GitHub, `cosign verify-blob-attestation` auf GitLab. Projekte können die Templates in `.cid/templates` überschreiben.

`config`-Keys der Workflow-Action: `templates`, `commit_pattern`, `title_maps`, `note_keywords`, `issue_prefix`,
`commit_limit` (Standard 1000).

## github-release-publish {#github-release-publish}

| | |
| --- | --- |
| Läuft, wenn | Release, `NCI_REPOSITORY_REMOTE` auf `https://github.com/` |
| Env | `GITHUB_TOKEN` (erforderlich) |
| Ressourcen | `releases` (GitHub `contents: write`) |

Erstellt einen Release-Entwurf für den Tag, lädt alle Release-Assets hoch und veröffentlicht ihn dann. Der Text ist
das erzeugte `github.changelog`; ohne es erzeugt GitHub die Notes. Tags, die keine stabile Version sind, werden als
Pre-Release markiert.

## gitlab-release-publish {#gitlab-release-publish}

| | |
| --- | --- |
| Läuft, wenn | Release auf GitLab (gitlab.com oder selbst gehostet) |
| Env | `CI_JOB_TOKEN` (bevorzugt), `GITLAB_TOKEN` (Personal Access Token) oder `GITLAB_BOT_TOKEN` (Projekt-Bot) |

Lädt jedes Release-Asset in die Generic Package Registry des Projekts hoch (ein Paket pro Modul, Version = Release) und
erstellt ein Release für den Tag mit Links zu den Paketdateien und dem erzeugten `gitlab.changelog` als Beschreibung.
