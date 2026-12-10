# Architektur

Diese Seite richtet sich an Entwickler, die CID ändern wollen. Sie erklärt, wie der Code aufgeteilt ist, wie Daten von
einem Repository bis zu einem laufenden CI-Job fließen und wo die einzelnen Teile liegen. Die Sicht für Anwender auf
dasselbe Modell steht unter [Pipeline-Modell](../concepts/pipeline-model.md).

## Zwei Hälften, ein Binary {#two-halves-one-binary}

Das Binary `cid` enthält zwei Programme, die sich den Großteil ihres Codes teilen:

- **Laufzeit**: plant eine Pipeline für das Repository im aktuellen Verzeichnis und führt ihre Steps aus (`cid plan`,
  `cid action run`, `cid x`). Das führt jeder erzeugte CI-Job aus.
- **Generator (App)**: rendert die CI-Konfiguration vieler Repositorys (`cid app-run`, `cid app-server`). Für jedes
  Repository klont er den Code, führt denselben Planungscode wie die Laufzeit aus und schreibt den Plan in die
  erzeugten Dateien.

Der Generator führt nie Actions aus, und die Laufzeit ändert nie ein Repository über die GitHub- / GitLab-API. Der in
den erzeugten Dateien gespeicherte Plan ist der Vertrag zwischen beiden:

```
                 generator (app-run / app-server)                       runtime (CI job)
repository ──► context ──► plan ──► render ──► .github/workflows/*   ──► cid plan execute --step <slug>
                                             .gitlab-ci.yml               ──► executor ──► action
                                             .cid/state-<provider>.json       └─► .dist/<slug>/
```

## Vom Repository zum Plan {#from-repository-to-plan}

1. **Kontext** (`pkg/context`): `NewAppContext` (CLI) oder `NewIsolatedAppContextFromDir` (App-Renderings) sammelt
   alles, was die Planung braucht: die zusammengeführte Konfiguration (`pkg/core/config`, eingebettete Standards plus
   `cid.yml`), die normalisierte Umgebung ([normalizeci](../concepts/normalizeci.md),
   `pkg/common/api.GetCIDEnvironment`) und die Module ([repoanalyzer](../concepts/repoanalyzer.md)). Die isolierte
   Variante ignoriert die Prozessumgebung und `.env`, damit sich parallele Renderings in `app-server` nicht gegenseitig
   sehen und die Zugangsdaten des Servers nicht erreichen.
2. **Katalog** (`pkg/builtin/builtincatalog`): baut die Action-Liste aus `builtinaction.GetActions(nil)`, den Workflow
   aus `builtinworkflow.GetWorkflows()` und die Executable-Kandidaten aus der eingebetteten `cid-index.json`.
   `Metadata()` einer Action ist die einzige Quelle für ihre Regeln, Zugriffe und Artefakte.
3. **Plan-Erzeugung** (`pkg/core/plangenerate.GeneratePlan`): wertet die [Regeln](../concepts/rules.md)
   (`pkg/core/rules`, CEL) pro Stage, Action und Modul aus, erzeugt pro Treffer einen `Step`, löst Executables auf,
   sammelt Netzwerkzugriffe und Registry-Mirrors (`pkg/lib/registrymirror`) und verknüpft Abhängigkeiten über
   Artefakttypen (`assignStepDependencies`).

Der Plan sind reine Daten (`plangenerate.Plan`): Steps mit Action, Modul, Environment, Zugriffen, Abhängigkeiten und
Konfiguration. Er kann ausgegeben (`cid plan generate`), in einer State-Datei gespeichert oder in eine Pipeline
eingebettet werden.

## Vom Plan zur CI-Konfiguration {#from-plan-to-ci-configuration}

`pkg/app` enthält den Generator. Die Teile, in Aufrufreihenfolge:

| Paket | Aufgabe |
| --- | --- |
| `appcmd` | Befehle `app-list`, `app-run`, `app-server`, Plattformauswahl aus der Umgebung |
| `appcore` | `ProcessRepository`: wählt den Plattform-Task für ein Repository |
| `appgithub`, `appgitlab` | Plattform-Tasks (`GitHubWorkflowTask`, `GitLabWorkflowTask`) und die Templates (`templates/wf-main.gohtml`), die die CI-Dateien rendern |
| `apptask` | gemeinsamer Task-Ablauf: klonen, Branch anlegen, rendern, committen und den Merge Request anlegen / aktualisieren (Dry-Run für den Server); GitLab nutzt ihn direkt, GitHub hat eine eigene Kopie des Ablaufs |
| `appconfig` | Workflow-Konfigurationen (Main, Release, Pull Request, Nightly), Runner-Tags, State-Datei, Speichern des Plans |
| `apptemplate` | das Template von `install.sh` |
| `appmergerequest` | Auto-Merge des CID-Merge-Requests |
| `appserver` | HTTP-Server für GitLab-Pipelines auf Abruf, S3-Cache, Zusammenführen gleicher Anfragen |

Für jeden Workflow-Typ erzeugt der Task einen Plan mit gesetztem `CID_WORKFLOW_TYPE`, und der Plattform-Renderer macht
aus jedem Step einen Job. Job-Abhängigkeiten kommen aus `RunAfter` des Steps, Artefakt-Downloads aus `UsesOutputOf`. Die
Pläne landen in `.cid/state-<provider>.json`; Server-Renderings betten sie stattdessen als Variablen
`CID_PLAN_<WORKFLOW>` ein. Plattformdetails: [GitHub](../app/github.md), [GitLab](../app/gitlab.md),
[GitLab-Servermodus](../app/server-gitlab.md).

## Vom Plan zum laufenden Step {#from-plan-to-a-running-step}

Ein erzeugter Job ruft `cid plan execute` mit dem gespeicherten Plan und einem `--step` auf. `pkg/cmd/plan.go` lädt den
Plan (`--state-file` / `--state-wf-name`, `--plan-env` oder ein neuer Plan, wenn nichts davon angegeben ist) und
übergibt ihn an `pkg/core/planexecute`:

1. `RunPlanStep` sucht die Action des Steps im Katalog und baut ihren `ActionExecutionContext`
   (`pkg/common/api.GetActionContext`): Modul, Pfade und die Umgebung, gefiltert auf `NCI_*` plus die Variablen, die
   die Action deklariert.
2. `RunAction` lädt den Step-State aus `.dist/<slug>/state.json`, trägt die Action ins Audit-Log ein und wählt den
   Executor für den Action-Typ (`pkg/core/actionexecutor`).
3. Der Executor führt die Action aus:
   - `builtin`: ruft die Go-Action mit einer Implementierung von `actionsdk.SDKClient` auf
     (`actionexecutor/builtin`).
   - `container`: startet die REST-API (`pkg/core/restapi`) auf einem Socket für den Step und startet das Image der
     Action (`actionexecutor/containeraction`).
4. Die Action führt Tools über das SDK aus (`ExecuteCommandV1`), das einen [Executable](../concepts/executables.md)-
   Kandidaten wählt (Host-Binary, Container oder Nix) und ihn ins Audit-Log schreibt. Ergebnisse gehen über
   `ArtifactUploadV1` nach `.dist/<slug>/`.
5. Der State wird nach `.dist/<slug>/state.json` zurückgeschrieben (`internal/state`); spätere Steps finden darüber
   ihre Inputs, siehe [Artefakte und State](../concepts/artifacts.md).

Mit `--egress-filter audit|block` führt `plan execute` die Steps nicht selbst aus: Es startet den
[Egress-Filter](../security/egress-filter.md) (`pkg/egress`) und startet sich selbst als Kindprozess darin neu.

## Wo was liegt {#where-things-live}

| Bereich | Ort |
| --- | --- |
| CLI-Einstiegspunkt / Befehle | `app.go`, `pkg/cmd` |
| Kontext (Konfiguration, Umgebung, Module) | `pkg/context`, `pkg/common/api`, `pkg/core/config` |
| Eingebaute Actions / Registry | `pkg/builtin/builtinaction`, `pkg/builtin/builtinaction/actions.go` |
| Eingebauter Workflow | `pkg/builtin/builtinworkflow/workflow-main.go` |
| Katalog-Zusammenbau, eingebaute Executables | `pkg/builtin/builtincatalog`, `pkg/core/catalog` |
| Action-SDK (Interfaces, erzeugte Mocks) | `pkg/core/actionsdk` |
| Plan-Erzeugung / -Ausführung | `pkg/core/plangenerate`, `pkg/core/planexecute` |
| Executors (builtin, container) | `pkg/core/actionexecutor` |
| REST-API für Container-Actions | `pkg/core/restapi` (`openapi.yaml`) |
| Regeln | `pkg/core/rules` |
| Operator-Einstellungen, Registry-Mirrors | `pkg/core/settings`, `pkg/lib/registrymirror` |
| Provenance, SBOM, Sigstore, Maven-Repository-Client | `pkg/core/provenance`, `pkg/lib/sbom`, `pkg/lib/sigstore`, `pkg/lib/mavenrepo` |
| Workflow-Generator (GitHub / GitLab / Server) | `pkg/app/*` |
| Egress-Filter | `pkg/egress` |
| Ausführungs-State | `internal/state` |
| Eingebettete Standardkonfiguration | `pkg/core/config/files` |

## Designregeln {#design-rules}

Diese Einschränkungen prägen die meisten Änderungen; wer eine davon bricht, merkt es meist an einer erzeugten Pipeline,
die anders aussieht, als der Code vermuten lässt.

- **Der Plan steht beim Rendern fest.** Regeln, Netzwerk-Allowlists und Berechtigungen entscheidet der Generator, und
  sie werden im Merge Request reviewt. Ein Job kann sie zur Laufzeit nicht erweitern.
- **Metadaten sind der Vertrag.** Alles, was der Generator über eine Action wissen muss (Regeln, Umgebung, Netzwerk,
  Berechtigungen, Artefakte), kommt aus `Metadata()`, das mit einem `nil`-SDK funktionieren muss.
- **Artefakttypen bestimmen den Graphen.** Ein Eintrag in `Input.Artifacts` erzeugt eine Job-Abhängigkeit und einen
  Artefakt-Download; die Stage-Reihenfolge allein zählt nur für `publish` und `deploy`.
- **Step-Namen sind Bezeichner.** Sie werden zu Job-Keys, `.dist/`-Verzeichnissen und State-Keys; das Umbenennen einer
  Action ändert daher jede erzeugte Pipeline.
- **Renderings sind isoliert.** Der Generator darf für Projektdaten weder die Prozessumgebung noch das
  Arbeitsverzeichnis oder `config.Current` lesen.
