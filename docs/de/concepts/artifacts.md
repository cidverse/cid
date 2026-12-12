# Artefakte und State

## Aufbau {#layout}

Jeder Step schreibt in ein eigenes Verzeichnis:

```
.dist/
  <step-slug>/
    state.json                          # step state: artifacts, audit log, consumed inputs
    egress.json                         # traffic summary, only when run under the egress filter
    <type>/[<format>/]<file>            # stored artifacts
```

- Uploads (`ArtifactUploadV1`) werden als `.dist/<step-slug>/<type>[/<format>]/<basename>` abgelegt.
- Die Artefakt-ID ist `<module>|<type>|<uploaded-file-path>`; `Artifact.Name` ist der Basis-Dateiname. Der Pfad hat
  kein Modul-Segment, ein Step, der denselben Dateinamen für zwei Module hochlädt, überschreibt ihn also.
- `state.json` ist die maßgebliche Quelle für die Artefaktsuche. In CI wandert nur `.dist/<step-slug>/` zwischen Jobs;
  ein Job führt die States aller heruntergeladenen Input-Verzeichnisse zusammen.

## Artefakte zwischen Jobs weitergeben {#passing-artifacts-between-jobs}

Der Abhängigkeitsgraph ergibt sich aus den Artefakttypen (siehe
[Pipeline-Modell](pipeline-model.md#dependencies)):

| Plattform | Erzeuger | Konsument |
| --- | --- | --- |
| GitHub Actions | `Upload Outputs` lädt `.dist/<slug>/` als `<slug>-<run-id>` hoch (1 Tag Aufbewahrung) | ein `Download Inputs > <producer>`-Step pro Input-Step |
| GitLab CI | `artifacts: paths: [.dist/<slug>/]` (läuft nach 1 Tag ab) | `dependencies:` listet die Input-Jobs |

Ein `input.artifacts`-Eintrag in einer Action erzeugt eine echte Job-Abhängigkeit **und** einen Artefakt-Download.
Deklariere nur Input-Typen, die ein Erzeuger tatsächlich ausgibt.

## Artefakttypen {#artifact-types}

| Typ | Formate | Erzeugt von |
| --- | --- | --- |
| `binary` | – (go / cargo), `jar` (ausführbare Jars) | `go-build`, `cargo-build`, `gradle-build`, `maven-build` |
| `crate` | – | `cargo-build` |
| `helm-chart` | `tgz` | `helm-build` |
| `docs` | `tar` | `hugo-build`, `rspress-build` |
| `pages` | `tar` | `github-pages-publish`, `gitlab-pages-publish` |
| `report` | `junit`, `cobertura`, `jacoco`, `go-coverage`, `trx`, `sarif`, `gl-codequality` | Test-, Lint- und Scan-Actions |
| `sbom` | `cyclonedx-json`, `spdx-json` (SPDX 2.3 / 3.0.1), `syft-json` | `syft-sbom`, `gradle-build`, `maven-build`, `sbom-merge` |
| `attestation` | `provenance` | jedes gespeicherte `binary` (`<binary>.provenance.json`) |
| `checksum` | `sha256` | `checksum-artifacts` |
| `signature` | `pgp`, `sigstore` | `sign-artifacts`, `sigstore-sign` |
| `maven-bundle` | `zip` | `gradle-build`, `maven-build` (Maven-Central-Portal-Bundles) |
| `maven-release-bundle` | `zip` | `maven-bundle-sign` (signiertes Bundle, Release-Asset) |
| `changelog` | – | `changelog-generate` |

## Reports in der CI-Oberfläche {#reports-in-the-ci-ui}

Reports werden beim Speichern verarbeitet:

- **GitHub**: SARIF-2.1.0-Reports werden mit `GITHUB_TOKEN` an die Code-Scanning-API hochgeladen (Actions mit der
  Ressource `security-events` bekommen `security-events: write`).
- **GitLab**: SARIF-Reports werden mit `gitlab-sarif-converter` in einen `gl-codequality`-Report umgewandelt (der
  Generator fügt den Konverter jedem Step hinzu, der SARIF erzeugt). `junit`-, `jacoco`- / `cobertura`- und
  `gl-codequality`-Reports werden als Job-`reports:` angehängt, und für Coverage-Erzeuger wird eine Coverage-Regex
  (`Test-Coverage:(\d+\.\d+)%`) gesetzt.

## Audit-Log {#audit-log}

Jeder Step-State hält fest, was gelaufen ist: die Action (bei Container-Actions mit ihrem per Digest fixierten Image),
die verwendeten Executables und Container-Images und bei Host-Executables deren Digest. Jeder Step-State enthält
außerdem die Audit-Logs seiner Input-Steps (`consumed_audit_events`), transitiv. Das
[Zusammenführen der SBOMs](../supply-chain/sbom.md) und die [Release-Attestation](../supply-chain/provenance.md) nutzen
das, um die Build-Tools aufzulisten.
