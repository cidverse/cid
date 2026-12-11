# Pipeline-Modell

CID baut eine Pipeline aus vier Schichten:

```
repository ──► modules ──► workflow (stages ──► actions) ──► plan (steps + dependencies) ──► CI jobs
```

## Module {#modules}

Ein **Modul** ist eine baubare Einheit des Repositorys, erkannt von
[repoanalyzer](https://github.com/cidverse/repoanalyzer) anhand der enthaltenen Dateien (`go.mod`,
`build.gradle(.kts)`, `pom.xml`, `package.json`, `Cargo.toml`, `pyproject.toml`, `*.csproj`, `Chart.yaml`, ...). Ein
Repository kann mehrere Module enthalten, auch mit unterschiedlichen Build-Systemen. `cid module list` zeigt sie an;
Details unter [Modulerkennung](repoanalyzer.md).

Jedes Modul hat:

| Eigenschaft | Beispiel | Regelvariable |
| --- | --- | --- |
| Name / Slug | `cid` | `MODULE_NAME`, `MODULE_SLUG` |
| Build-System | `gomod`, `gradle`, `maven`, `npm`, `cargo`, `dotnet`, `pyproject-poetry`, `pyproject-uv`, `helm`, `ansible`, `rspress` | `MODULE_BUILD_SYSTEM` |
| Build-System-Syntax | `groovy`, `kotlin` (gradle) | `MODULE_BUILD_SYSTEM_SYNTAX` |
| Rolle | `site` (statische Seite / Doku), `library`, `application`, `test` (nicht klassifizierte Module sind `application`) | `MODULE_ROLE` |
| Konfigurations- / Spezifikationstyp | `renovate`, `github-workflow`, `openapi`, ... | `MODULE_CONFIG_TYPE`, `MODULE_SPECIFICATION_TYPE` |
| Deployment-Typ / -Spec | `helm`, `helmfile` | `MODULE_DEPLOYMENT_TYPE`, `MODULE_DEPLOYMENT_SPEC` |
| Dateien | relative Pfade im Modul | `MODULE_FILES` |
| Submodule | verschachtelte Build-Dateien (z. B. Gradle-Subprojekte) | – |

## Workflows und Stages {#workflows-and-stages}

Ein **Workflow** ist eine geordnete Liste von **Stages**, jede davon eine Liste von **Actions**. Stages und Actions
können [Regeln](rules.md) tragen; eine Action wird nur geplant, wenn die Stage-Regeln, die Action-Regeln des Workflows
und die Metadaten-Regeln der Action selbst alle zutreffen.

CID liefert einen eingebauten Workflow mit, [`main`](../workflows/main.md), mit den Stages:

`build` → `test` → `lint` → `package` → `scan` → `publish` → `deploy`

Der Generator rendert denselben Workflow mehrmals mit unterschiedlichem **Workflow-Typ** (`main`, `release`,
`pull-request`, `nightly`), der in Regeln als `CID_WORKFLOW_TYPE` verfügbar ist.

## Actions {#actions}

Eine **Action** ist eine einzelne Aufgabe, z. B. `go-build` oder `trivyfs-scan`. Ihre Metadaten deklarieren:

| Feld | Bedeutung |
| --- | --- |
| `name`, `description`, `category` | Identität und Gruppierung im Katalog |
| `scope` | `project` (ein Step pro Projekt) oder `module` (ein Step pro passendem Modul) |
| `rules` | CEL-Regeln, die festlegen, wo die Action greift |
| `runIfChanged` | Pfad-Globs; GitLab-Merge-Request-Pipelines führen den Job nur aus, wenn sich diese geändert haben |
| `access.env` | Umgebungsvariablen, die die Action lesen darf (secret, required, pattern, network url) |
| `access.executables` | benötigte Tools und Versions-Constraints |
| `access.network` | Hosts, die die Action erreichen darf (Allowlists, Registry-Mirrors) |
| `access.resources` | Plattform-Berechtigungen: `releases`, `packages`, `security-events`, `attestations`, `pages` |
| `access.idTokens` | OIDC-ID-Tokens, die der Job bereitstellen muss (z. B. Sigstore) |
| `input.artifacts` / `output.artifacts` | konsumierte / erzeugte Artefakttypen, sie bestimmen den Step-Graphen |

Action-Typen:

- `builtin`: in Go innerhalb von CID implementiert, siehe den [Katalog](../actions/index.md).
- `container`: läuft in einem Container-Image und spricht über eine REST-API mit CID.
- `githubaction`: reserviert, nicht implementiert.

## Plan {#plan}

Die Plan-Erzeugung macht aus dem Workflow einen **Plan**, eine flache Liste von **Steps**:

1. Den Workflow und die Actions auswählen, deren Stage- und Workflow-Regeln zutreffen.
2. Für jede Action einen Step pro Projekt (Scope `project`) oder pro passendem Modul (Scope `module`) anlegen.
3. Treffen die Regeln mit den Projektvariablen nicht zu, werden sie pro **Deployment-Environment** (GitHub- /
   GitLab-Environments und deren Variablen) erneut ausgewertet. Jeder Treffer wird ein Step, der an dieses Environment
   gebunden ist, z. B. `helm-deploy` einmal pro Environment, das `DEPLOYMENT_*`-Variablen definiert.
4. Executable-Constraints gegen die bekannten Kandidaten auflösen; mit `--pin` werden die exakten Versionen in den Plan
   geschrieben.
5. Netzwerkzugriff hinzufügen: Hosts der Action, Repository-Hosts der Module, Hosts von `NetworkURL`-Variablen,
   Registry-[Mirrors](../app/operator-config.md).
6. Abhängigkeiten verdrahten (siehe unten) und die Steps topologisch sortieren.

### Abhängigkeiten {#dependencies}

Steps werden über den **Artefakttyp** verbunden, nicht über die Reihenfolge der Stages:

- Ein Step, der einen `input.artifacts`-Typ deklariert, hängt von jedem Step ab, dessen `output.artifacts` diesen Typ
  erzeugt (`RunAfter`, CI `needs`), und lädt dessen Ergebnisse herunter (`UsesOutputOf`, CI-Artefakt-Download).
- Steps in `publish` und `deploy` hängen zusätzlich von jedem Step einer früheren Stage ab.
- Ein Step ist nie sein eigener Erzeuger, eine Action kann also denselben Typ konsumieren und erzeugen (z. B.
  `sbom-merge`).

Alles andere läuft parallel, soweit das CI-System es zulässt.

### Step-Identität {#step-identity}

Step-Namen enthalten Modul und Environment, z. B. `go-build-cid` oder `helm-deploy-app-production`. Der Slug des Namens
ist der Job-Key und das Verzeichnis `.dist/<slug>/`. Das Umbenennen einer Action ändert daher Job-Namen und State-Keys.

### Speicherung {#storage}

| Wo | Format |
| --- | --- |
| `cid plan generate` | JSON auf stdout |
| `.cid/state-github.json`, `.cid/state-gitlab.json` | gerendert von der [App](../app/index.md), ein Plan pro Workflow |
| `CID_PLAN_<WORKFLOW>` | base64(gzip(JSON)), eingebettet in server-gerenderte GitLab-Pipelines |

## Ausführung {#execution}

`cid plan execute` führt die ausgewählten Steps in topologischer Reihenfolge aus. Für jeden Step:

1. Baut es den Action-Kontext: Modul, gefilterte Umgebung (`NCI_*` + deklarierte `access.env`), Artefakte der
   Input-Steps, konfigurierte Mirrors.
2. Führt es die Action mit dem passenden Executor aus (builtin oder container).
3. Legt es Ergebnisse und den Step-State in `.dist/<step-slug>/` ab (siehe [Artefakte](artifacts.md)).

Filter: `--stage`, `--step` (per ID oder Slug). `--step` führt keine Abhängigkeiten aus; in CI übernimmt das der
Job-Graph.
