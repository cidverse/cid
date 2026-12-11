# CID-Build-Typ v1

`buildType: https://cidverse.github.io/cid/supply-chain/build-type-v1`

Diese Seite definiert den [SLSA-v1-Build-Typ](https://slsa.dev/spec/v1.1/provenance#buildType) der Provenance, die CID
erzeugt: die Statements pro Binary (`<artifact>.provenance.json`) und die Release-Attestation
(`release.intoto.sigstore.json`), siehe [Build-Provenance](provenance.md). Sie legt fest, wie die externen und internen
Parameter, die aufgelösten Abhängigkeiten, die Laufdetails und die Annotationen zu lesen sind.

- **Kompatibilität**: v1 erhält nur abwärtskompatible Änderungen (neue optionale Felder). Eine inkompatible Änderung
  bekommt eine neue Version auf einer eigenen Seite; diese Seite bleibt bestehen.
- **Release-Attestation**: beschreibt den Pipeline-Lauf, keinen Step. Sie hat keine externen `step`-Parameter und keine
  jobspezifischen internen Parameter (`runner`, `pipeline.job_id`, `pipeline.job_name`).
- **GitHub Artifact Attestation**: nutzt stattdessen den Build-Typ von GitHub, mit den internen Parametern dieser Seite
  unter `internalParameters.cid` (siehe [GitHub Artifact Attestations](provenance.md#github-artifact-attestations)).
- **Frühere Releases** nutzten den unversionierten Bezeichner `https://github.com/cidverse/cid` mit denselben Parametern
  und Annotation-Schlüsseln ohne Präfix (`module`, `step`, ...).

## Externe Parameter {#external-parameters}

Werte, die der Auslöser des Builds kontrolliert. Leere Werte werden weggelassen.

| Feld | Beschreibung |
| --- | --- |
| `source` | Quell-Repository und Ref, `git+<remote>@<ref>` (z. B. `git+https://github.com/org/repo@refs/tags/v1.0.0`). |
| `workflow.path` | CI-Konfiguration, die den Build ausgeführt hat (`NCI_PIPELINE_CONFIG_FILE`). |
| `workflow.ref` | Vollständig qualifizierte Ref, die gebaut wurde (`refs/heads/…`, `refs/tags/…`). |
| `workflow.repository` | Projekt-URL. |
| `workflow.trigger` | Pipeline-Auslöser (`push`, `merge_request`, …). |
| `step.name` / `step.slug` | Plan-Step, der das Artefakt erzeugt hat. |
| `step.stage` / `step.action` | Workflow-Stage und Action dieses Steps. |
| `step.module` / `step.environment` | Modul und Environment, für die der Step lief. |
| `merge_request.id` / `.source_branch` / `.target_branch` | Gesetzt bei Merge- / Pull-Request-Builds. |

## Interne Parameter {#internal-parameters}

Informative Werte, die die Plattform setzt. Es wird nur eine ausgewählte Menge festgehalten, nie die rohe Umgebung.

| Feld | Beschreibung |
| --- | --- |
| `platform.service` / `platform.nci_version` | Slug des CI-Dienstes und Version der normalizeci-Spezifikation. |
| `runner.{id,name,type,os,arch,version}` | Runner, der den Job ausgeführt hat. |
| `pipeline.{id,attempt,job_id,job_name,url}` | Pipeline- / Job-Kennungen. |

## Aufgelöste Abhängigkeiten {#resolved-dependencies}

1. Die Quell-Revision: `uri` = `source`, Digest `gitCommit` (+ `sha1`) bei SHA-1-Repositorys.
2. Jede Container-Action und jedes Executable, das lief (aus dem Audit-Log), mit ihrer per Digest fixierten `uri`
   (Container-Image, Nix-Store-Pfad), Digest und der lesbaren Referenz (`org.opencontainers.image.ref.name`) / Version (`cid.version`) als Annotationen. Host-Executables
   haben keine fixierte URI: CID hält beim Ausführen den SHA-256 des Binarys fest (Audit-Payload `digest`), sie werden
   mit Name und Digest aufgeführt. Eingebaute Actions sind Teil von CID und durch den Builder abgedeckt.
3. Aus früheren Steps konsumierte Artefakte (`UsesOutputOf`), mit Name und SHA-256-Digest, annotiert mit erzeugendem
   `cid.step`, `cid.module`, `cid.type` und `cid.format` (`cid.format_version`, sofern bekannt).

## Laufdetails {#run-details}

| Feld | Wert |
| --- | --- |
| `builder.id` | GitHub: `<server>/<owner>/<repo>/<workflow path>@<ref>` (`GITHUB_WORKFLOW_REF`). GitLab: `<project url>/-/runners/<runner id>`. Sonst `https://github.com/cidverse/cid`. |
| `builder.version` | `cid`-Version und `cid-commit`. |
| `builder.builderDependencies` | Das CID-Binary mit seinem SHA-256-Digest. |
| `metadata.invocationId` | Job-URL (GitHub: Run-URL + `/attempts/<n>`), sonst `<pipeline id>-<attempt>`. |
| `metadata.startedOn` / `finishedOn` | Start des Jobs (weggelassen, wenn unbekannt) und Zeitpunkt der Provenance-Erzeugung. |

## Annotationen {#annotations}

Annotationen sind nicht durch den Build-Typ abgegrenzt, daher versieht CID seine Schlüssel mit dem Präfix `cid.`.

| Schlüssel | Verwendet an | Beschreibung |
| --- | --- | --- |
| `cid.module` | Subjects, konsumierte Artefakte | Modul, das die Datei erzeugt hat. |
| `cid.step` | Subjects, konsumierte Artefakte | Plan-Step, der die Datei erzeugt hat. |
| `cid.type` / `cid.format` | Release-Subjects, konsumierte Artefakte | Artefakttyp / -format (z. B. `binary`, `sbom` / `cyclonedx-json`). |
| `cid.format_version` | konsumierte Artefakte | Formatversion, sofern bekannt (z. B. SPDX `2.3` / `3.0.1`). |
| `cid.bundle` | Release-Subjects | Release-Name des Maven-Central-Portal-Bundles, aus dem die Datei stammt. |
| `cid.version` | Tools | Version des Tools. |
| `org.opencontainers.image.ref.name` | Tools | Lesbare Referenz (z. B. Image-Tag) eines per Digest fixierten Tools. |
