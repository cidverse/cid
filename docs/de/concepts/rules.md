# Regeln

Workflows, Stages, Workflow-Actions und Action-Metadaten entscheiden über Regeln, was läuft. Eine Regel ist ein
[CEL](https://cel.dev/)-Ausdruck (`type: cel`, der Standard und einzige unterstützte Typ), der zu `true` auswerten muss.
Enthält eine Liste mehrere Regeln, reicht **eine** zutreffende; eine leere Liste trifft immer zu. Ein Ausdruck, der
sich nicht auswerten lässt (z. B. wegen einer fehlenden Variablen), gilt als nicht zutreffend.

```yaml
rules:
  - type: cel
    expression: MODULE_BUILD_SYSTEM == "gomod" && CID_WORKFLOW_TYPE == "release"
```

## Variablen {#variables}

### Immer verfügbar {#always-available}

| Variable | Beschreibung |
| --- | --- |
| `CID_WORKFLOW_TYPE` | `main`, `release`, `pull-request`, `nightly` (leer bei lokalen Läufen) |
| `NCI_COMMIT_REF_TYPE` | `branch` oder `tag` |
| `NCI_COMMIT_REF_NAME` | Branch- oder Tag-Name |
| `NCI_COMMIT_REF_PATH` | z. B. `branch/main`, `tag/v1.2.3` |
| `NCI_REPOSITORY_HOST_TYPE` | `github`, `gitlab`, ... |
| `NCI_REPOSITORY_HOST_SERVER` | z. B. `github.com` |
| `ENV` | Map der vollständigen (gefilterten) Umgebung inklusive CI/CD-Variablen; Secrets sind zur Planzeit `***` |

### Projekt-Scope {#project-scope}

| Variable | Beschreibung |
| --- | --- |
| `PROJECT_BUILD_SYSTEMS` | Build-Systeme aller Module |
| `PROJECT_MODULE_ROLES` | Rollen aller Module mit Build-System (`site`, `library`, `application`, `test`) |
| `PROJECT_BUILD_SYSTEM_ROLES` | `<build-system>:<role>` aller Module mit Build-System (z. B. `gomod:application`) |
| `PROJECT_SPECIFICATION_TYPES` | Spezifikationstypen aller Module |
| `PROJECT_CONFIG_TYPES` | Konfigurationstypen aller Module (z. B. `renovate`, `github-workflow`) |
| `PROJECT_DEPLOYMENT_TYPES` | Deployment-Typen aller Module |
| `PROJECT_LANGUAGES` | Sprachen aller Module |

### Modul-Scope {#module-scope}

`MODULE_NAME`, `MODULE_SLUG`, `MODULE_TYPE`, `MODULE_BUILD_SYSTEM`, `MODULE_BUILD_SYSTEM_SYNTAX`, `MODULE_ROLE`, `MODULE_CONFIG_TYPE`,
`MODULE_SPECIFICATION_TYPE`, `MODULE_DEPLOYMENT_SPEC`, `MODULE_DEPLOYMENT_TYPE`, `MODULE_FILES`.

Diese Namen sind reserviert: CI/CD-Variablen mit demselben Namen werden beim Aufbau des Regelkontexts ignoriert.

## Funktionen {#functions}

Neben der CEL-Standardbibliothek (`size`, `in`, `exists`, `startsWith`, ...) stellt CID die Hilfsfunktionen von
[go-rules](https://github.com/cidverse/go-rules) bereit, z. B.:

| Funktion | Beispiel |
| --- | --- |
| `getMapValue(map, key)` | `getMapValue(ENV, "SONAR_TOKEN") != ""` (leerer String, wenn nicht vorhanden) |
| `hasPrefix(value, prefix)` | `hasPrefix(ENV["NCI_REPOSITORY_REMOTE"], "https://github.com/")` |
| `contains(list, value)` | `contains(PROJECT_CONFIG_TYPES, "renovate")` |

Nutze für optionale Variablen `getMapValue(ENV, ...)` statt `ENV["..."]`: Der Zugriff auf einen fehlenden Key ist ein
Auswertungsfehler, und die Regel trifft nicht zu.

## Planzeit vs. Laufzeit {#plan-time-vs-runtime}

Regeln werden ausgewertet, wenn der Plan erzeugt wird, also wenn die [App](../app/index.md) die Pipeline rendert. Der
Plan legt fest, welche Steps existieren. Um eine Action zu aktivieren, die von einer CI/CD-Variablen abhängt
(`SONAR_TOKEN`, `GPG_PRIVATE_KEY`, `HELM_OCI_REPOSITORY`, ...), setzt du die Variable und renderst neu.
Secret-Variablen sehen Regeln nur als `***` (vorhanden / nicht vorhanden), nie mit ihrem Wert.

## Environments {#environments}

Treffen die Regeln einer Action mit den Projektvariablen nicht zu, werden sie für jedes Deployment-Environment des
Repositorys mit dessen Variablen erneut ausgewertet. Jedes passende Environment erzeugt einen eigenen Step, der an
dieses Environment gebunden ist (GitHub `environment:`, GitLab `environment: name:`). Der Generator übergibt nur die
Environments, deren Name auf das Environment-Muster des Workflows passt (z. B. `release-.*` für den
Release-Workflow).

Die Projektvariablen enthalten bereits die Variablen des Workflow-Environments (`main`, `release`, `nightly`) und, für
`deploy`-Steps von Deployment-Modulen, die des Environments des Moduls. Diese Steps laufen in diesem Environment, siehe
[Geschützte Environments](../security/environments.md).
