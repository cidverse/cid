# Workflow Catalog

A workflow is the ordered list of stages, and the actions in each stage, that CID plans for a repository (see
[Pipeline model](../concepts/pipeline-model.md#workflows-and-stages)). Plan generation uses the first workflow in the
catalog whose rules match the project.

| Workflow | Source | Stages | Used for |
| --- | --- | --- | --- |
| [`main`](main.md) | builtin | `build`, `test`, `lint`, `package`, `scan`, `publish`, `deploy` | every repository; all generated pipelines |

`cid stage list` prints the stages of every loaded workflow, `-w <name>` limits it to one.

## Workflow types

The generated Main, Release, Pull Request and Nightly pipelines don't use different workflows. The generator plans the
same workflow once per [workflow type](main.md#workflow-types) and exposes the type to rules as `CID_WORKFLOW_TYPE`;
the workflow's rules decide which stages and actions apply to each type.

## Workflows from catalogs

Catalog files can define workflows (`workflows:`), but CID currently doesn't load them from external catalogs: only
their actions and executables are used, so `main` is always selected.
