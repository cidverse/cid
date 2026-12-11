# CID build type v1

`buildType: https://cidverse.github.io/cid/supply-chain/build-type-v1`

This page defines the [SLSA v1 build type](https://slsa.dev/spec/v1.1/provenance#buildType) of the provenance CID
generates: the per-binary statements (`<artifact>.provenance.json`) and the release attestation
(`release.intoto.sigstore.json`), see [Build Provenance](provenance.md). It defines how to read the external and
internal parameters, the resolved dependencies, the run details and the annotations.

- **Compatibility**: v1 only gets backwards compatible changes (new optional fields). An incompatible change gets a new
  version on its own page; this page stays.
- **Release attestation**: describes the pipeline run, not a step. It has no `step` external parameters and no
  job-specific internal parameters (`runner`, `pipeline.job_id`, `pipeline.job_name`).
- **GitHub artifact attestation**: uses GitHub's build type instead, with the internal parameters of this page under
  `internalParameters.cid` (see [GitHub artifact attestations](provenance.md#github-artifact-attestations)).
- **Earlier releases** used the unversioned identifier `https://github.com/cidverse/cid` with the same parameters and
  unprefixed annotation keys (`module`, `step`, ...).

## External parameters

Values controlled by whoever triggered the build. Empty values are omitted.

| Field | Description |
| --- | --- |
| `source` | Source repository and ref, `git+<remote>@<ref>` (e.g. `git+https://github.com/org/repo@refs/tags/v1.0.0`). |
| `workflow.path` | CI configuration that ran the build (`NCI_PIPELINE_CONFIG_FILE`). |
| `workflow.ref` | Fully qualified ref that was built (`refs/heads/…`, `refs/tags/…`). |
| `workflow.repository` | Project URL. |
| `workflow.trigger` | Pipeline trigger (`push`, `merge_request`, …). |
| `step.name` / `step.slug` | Plan step that produced the artifact. |
| `step.stage` / `step.action` | Workflow stage and action of that step. |
| `step.module` / `step.environment` | Module and environment the step ran for. |
| `merge_request.id` / `.source_branch` / `.target_branch` | Set for merge / pull request builds. |

## Internal parameters

Informational values set by the platform. Only a curated set is recorded, never the raw environment.

| Field | Description |
| --- | --- |
| `platform.service` / `platform.nci_version` | CI service slug and normalizeci spec version. |
| `runner.{id,name,type,os,arch,version}` | Runner that executed the job. |
| `pipeline.{id,attempt,job_id,job_name,url}` | Pipeline / job identifiers. |

## Resolved dependencies

1. The source revision: `uri` = `source`, digest `gitCommit` (+ `sha1`) for SHA-1 repositories.
2. Every container action and executable that ran (from the audit log), with their digest-pinned `uri` (container
   image, nix store path), digest, and the human readable reference (`org.opencontainers.image.ref.name`) / version (`cid.version`) as annotations. Host executables have no
   pinned uri: CID records the SHA-256 of the binary when it runs (audit payload `digest`), they are listed by name and
   digest. Builtin actions are part of CID and covered by the builder.
3. Artifacts consumed from earlier steps (`UsesOutputOf`), by name and SHA-256 digest, annotated with the producing
   `cid.step`, `cid.module`, `cid.type` and `cid.format` (`cid.format_version` where known).

## Run details

| Field | Value |
| --- | --- |
| `builder.id` | GitHub: `<server>/<owner>/<repo>/<workflow path>@<ref>` (`GITHUB_WORKFLOW_REF`). GitLab: `<project url>/-/runners/<runner id>`. Otherwise `https://github.com/cidverse/cid`. |
| `builder.version` | `cid` version and `cid-commit`. |
| `builder.builderDependencies` | The CID binary, with its SHA-256 digest. |
| `metadata.invocationId` | Job URL (GitHub: run URL + `/attempts/<n>`), otherwise `<pipeline id>-<attempt>`. |
| `metadata.startedOn` / `finishedOn` | Job start (omitted if unknown) and time of provenance generation. |

## Annotations

Annotations are not scoped by the build type, so CID prefixes its keys with `cid.`.

| Key | Used on | Description |
| --- | --- | --- |
| `cid.module` | subjects, consumed artifacts | Module that produced the file. |
| `cid.step` | subjects, consumed artifacts | Plan step that produced the file. |
| `cid.type` / `cid.format` | release subjects, consumed artifacts | Artifact type / format (e.g. `binary`, `sbom` / `cyclonedx-json`). |
| `cid.format_version` | consumed artifacts | Format version where known (e.g. SPDX `2.3` / `3.0.1`). |
| `cid.bundle` | release subjects | Release name of the Maven Central Portal bundle the file was taken from. |
| `cid.version` | tools | Version of the tool. |
| `org.opencontainers.image.ref.name` | tools | Human readable reference (e.g. image tag) of a digest-pinned tool. |
