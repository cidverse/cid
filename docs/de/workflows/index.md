# Workflow-Katalog

Ein Workflow ist die geordnete Liste von Stages und den Actions jeder Stage, die CID für ein Repository plant (siehe
[Pipeline-Modell](../concepts/pipeline-model.md#workflows-and-stages)). Die Plan-Erzeugung nutzt den ersten Workflow im
Katalog, dessen Regeln auf das Projekt zutreffen.

| Workflow | Quelle | Stages | Verwendet für |
| --- | --- | --- | --- |
| [`main`](main.md) | eingebaut | `build`, `test`, `lint`, `package`, `scan`, `publish`, `deploy` | jedes Repository; alle erzeugten Pipelines |

`cid stage list` gibt die Stages jedes geladenen Workflows aus, `-w <name>` beschränkt die Ausgabe auf einen.

## Workflow-Typen {#workflow-types}

Die erzeugten Pipelines Main, Release, Pull Request und Nightly nutzen keine unterschiedlichen Workflows. Der Generator
plant denselben Workflow einmal pro [Workflow-Typ](main.md#workflow-types) und stellt den Typ Regeln als
`CID_WORKFLOW_TYPE` bereit; die Regeln des Workflows entscheiden, welche Stages und Actions für den jeweiligen Typ
gelten.

## Workflows aus Katalogen {#workflows-from-catalogs}

Katalogdateien können Workflows definieren (`workflows:`), aus externen Katalogen lädt CID sie derzeit aber nicht: Es
werden nur deren Actions und Executables genutzt, daher wird immer `main` gewählt.
