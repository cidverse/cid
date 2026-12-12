# Signierung und Checksummen

## Checksummen {#checksums}

`checksum-artifacts` läuft in Release-Workflows von Projekten mit einem `gomod`-, `cargo`-, `gradle`- oder
`maven`-Modul der Rolle `application` (Bibliotheken erzeugen keine Binaries). Es schreibt:

- `<asset>.sha256` pro Binary,
- `SHA256SUMS` mit allen Binaries (Modul `root`).

Reine Java-Bibliotheksprojekte bekommen den Step ebenfalls; er findet kein Binary und überspringt.

```bash
sha256sum -c SHA256SUMS --ignore-missing
```

## Signiermethode wählen {#choosing-a-signing-method}

Signiert wird in Release-Workflows von Projekten mit Binaries oder SBOMs (Anwendungs- und Bibliotheksmodule jedes Build-Systems, das
`syft-sbom` unterstützt), damit keine SBOM unsigniert veröffentlicht wird. Höchstens eine der beiden Signier-Actions wird geplant:

| Bedingung (Planzeit) | Signierung |
| --- | --- |
| `GPG_PRIVATE_KEY` gesetzt | `sign-artifacts` (GPG) |
| sonst, auf github.com / gitlab.com und `CID_SIGSTORE_SIGN != "false"` | `sigstore-sign` (schlüssellos) |
| sonst | keine |

Die Entscheidung ist eine Regel zur Planzeit, mit konfiguriertem GPG erreicht der Schlüssel den Sigstore-Job also nie
und umgekehrt.

## Sigstore (schlüssellos) {#sigstore-keyless}

`sigstore-sign` erstellt **eine** Release-Attestation, `release.intoto.sigstore.json`:

- ein in-toto-SLSA-Statement mit jedem Release-Binary, jeder CID-SBOM und jedem Maven-Central-Portal-Bundle (das Zip
  und jede enthaltene Datei) als Subject, in das die Provenance der einzelnen Binaries übernommen wird,
- als DSSE mit der OIDC-Identität des CI-Jobs signiert (GitLab: Job-`id_tokens` mit Audience `sigstore`, gerendert aus
  `access.idTokens`; GitHub: `id-token: write`),
- im öffentlichen Rekor-Transparenzlog festgehalten (das legt Repository- und Workflow-Namen offen; abschaltbar mit
  `CID_SIGSTORE_SIGN=false`),
- auf github.com ergänzt um eine GitHub Artifact Attestation derselben Dateien (separates Statement mit dem Build-Typ
  von GitHub-Workflows, `attestations: write`).

Die `.provenance.json`-Dateien der einzelnen Binaries werden in diesem Modus nicht veröffentlicht. Befehle zur
Verifikation (cosign, `gh attestation verify`) stehen unter [Provenance](provenance.md#release-attestation).

Maven-Veröffentlichungen werden von `maven-bundle-sign` (Bundles) / `maven-publish` pro Datei signiert (`.sigstore.json`), siehe
[Provenance: Java-Bibliotheken](provenance.md#java-libraries-maven--gradle).

## GPG {#gpg}

`sign-artifacts` signiert mit `GPG_PRIVATE_KEY` / `GPG_PASSPHRASE` jedes:

- Binary und seine `<binary>.provenance.json`,
- CID-SBOM,
- `SHA256SUMS`,

und speichert abgetrennte `<file>.asc`-Signaturen, die die Release-Publisher anhängen.

```bash
gpg --verify linux_amd64.asc linux_amd64
```

Maven-Veröffentlichungen nutzen einen eigenen Schlüssel (`MAVEN_GPG_SIGN_PRIVATEKEY`), siehe
[Java-Actions](../actions/java.md#maven-bundle-sign).
