# Modulerkennung (repoanalyzer)

CID braucht keine Pipeline-Konfiguration, weil es selbst herausfindet, was ein Repository enthält.
[repoanalyzer](https://github.com/cidverse/repoanalyzer) durchsucht das Projektverzeichnis und liefert eine Liste von
**Modulen**: die gefundenen Build-Systeme, Spezifikationen, Konfigurationen und Deployments. Jedes Modul bekommt dann
die Actions, deren [Regeln](rules.md) darauf zutreffen, siehe [Pipeline-Modell](pipeline-model.md#modules).

```
repository files ──► repoanalyzer scanners ──► deduplicate ──► modules ──► rules ──► plan
```

`cid module list` gibt das Ergebnis für das aktuelle Verzeichnis aus.

## Scannen {#scanning}

1. **Dateiliste**: Alle Dateien des Projektverzeichnisses werden einmal gesammelt. `.git`, `.svn`, `.hg`,
   `node_modules` und `vendor` werden immer übersprungen; `.gitignore`- und `.cidignore`-Dateien (in jedem Verzeichnis,
   mit Negation) schließen weitere aus. Module in einem `testdata`-Verzeichnis werden verworfen.
2. **Scanner**: Jeder Scanner sucht seine Marker-Dateien in dieser Liste und legt pro Treffer ein Modul an; das
   Modulverzeichnis ist das Verzeichnis der Marker-Datei.
3. **Deduplizierung**: Pro Verzeichnis darf nur ein Build-System-Modul derselben Kategorie existieren, das
   spezifischste gewinnt. Eine `package.json` neben einer `rspress.config.ts` ist ein `rspress`-Modul, nicht `npm`; eine
   Hugo-Site mit einer `go.mod` für Hugo-Module ist `hugo`, nicht `gomod`.

Um ein Verzeichnis aus der Pipeline herauszuhalten, trag es in `.cidignore` ein (gleiche Syntax wie `.gitignore`).

## Modultypen {#module-types}

| Typ (`MODULE_TYPE`) | Was | Erkannt an |
| --- | --- | --- |
| `build_system` | etwas, das gebaut, getestet und veröffentlicht wird | siehe unten |
| `spec` | API-Spezifikationen (`openapi`, `asyncapi`) | `openapi.{yaml,json}`, `*.openapi.{yaml,json}`, `asyncapi.yml`, `*.asyncapi.{yaml,yml}` |
| `config` | CI- / Tooling-Konfiguration (`renovate`, `github-workflow`, `gitlab-ci`) | `renovate.json`, `.renovaterc.json`, `.github/workflows/*.yml`, `.gitlab-ci.yml` |
| `deployment` | Deployment-Definitionen (`deployment-dotenv`, `deployment-helmfile`) | `.env-<environment>` im Projekt-Root (mit `DEPLOYMENT_TYPE`), `helmfile.yaml(.gotmpl)` |

### Build-Systeme {#build-systems}

| Build-System (`MODULE_BUILD_SYSTEM`) | Marker-Datei | Syntax (`MODULE_BUILD_SYSTEM_SYNTAX`) |
| --- | --- | --- |
| `gomod` | `go.mod` | |
| `gradle` | `build.gradle`, `build.gradle.kts` | `groovy`, `kotlin` |
| `maven` | `pom.xml` | |
| `npm` | `package.json` | |
| `rspress` | `rspress.config.{ts,js,mjs}` | |
| `quartz` | `quartz.config.ts` | |
| `hugo` | `hugo.{toml,yaml,yml,json}` oder `config.{toml,yaml,yml,json}` neben einem `content/`-Verzeichnis | |
| `mkdocs` | `mkdocs.y(a)ml` | `mkdocs-techdocs` (mit `catalog-info.yaml`) |
| `pyproject-poetry`, `pyproject-uv`, `setup.py`, `pipfile`, `python-requirements.txt` | `pyproject.toml` + `poetry.lock` / `uv.lock`, `setup.py`, `Pipfile`, `requirements.txt` | |
| `cargo` | `Cargo.toml` | |
| `dotnet` | `*.sln`, `*.slnx`, `*.csproj` | `sln`, `slnx`, `csproj` |
| `composer` | `composer.json` | |
| `helm` | `Chart.yaml` | |
| `ansible` | `playbook.y(a)ml`, `*-playbook.yaml` | |
| `container` | `Dockerfile`, `Containerfile`, `*.Dockerfile`, `*.Containerfile`, `*.sh`-Skripte, die `buildah from` aufrufen | `containerfile`, `buildah-script` |
| `nix` | `flake.nix` | `flake` |

Ob CID Actions für ein Build-System hat, steht im [Action-Katalog](../actions/index.md).

## Moduldaten {#module-data}

Neben Typ und Build-System trägt ein Modul:

| Feld | Verwendet für |
| --- | --- |
| Name / Slug | Step-Namen und Job-Keys (`go-build-<slug>`), Artefakt-IDs |
| Sprache (`PROJECT_LANGUAGES`) | Regeln, z. B. `go`, `java`, `kotlin`, `typescript` |
| Abhängigkeiten | deklarierte Abhängigkeiten mit Version und Scope |
| Repositorys | externe Paket- / Chart- / Image-Repositorys, aus denen das Modul bezieht (npm-Registries, Maven-Repositorys, Helm-Repositorys, ...). Ihre Hosts werden zur [Netzwerk-Allowlist](../security/index.md#network-allow-lists) des Steps hinzugefügt und durch [Registry-Mirrors](../app/operator-config.md) ersetzt |
| Submodule | verschachtelte Build-Dateien, z. B. Gradle-Subprojekte oder Maven-Module |
| Dateien | alle Projektdateien, verfügbar als `MODULE_FILES` |

## Wie CID es nutzt {#how-cid-uses-it}

- **Planung**: `plan generate` wertet jede Workflow-Action gegen jedes Modul aus; Actions mit Modul-Scope legen einen
  Step pro passendem Modul an.
- **Regeln**: Modulfelder sind die `MODULE_*`-Variablen, die Vereinigung über alle Module die `PROJECT_*`-Variablen
  ([Regeln](rules.md#variables)).
- **Actions**: Eine Action bekommt ihr Modul über das SDK (`ModuleExecutionContextV1`); Container-Actions über
  `/v1/repoanalyzer/module` der REST-API.
- **App-Renders**: Der Generator führt denselben Scan auf dem geklonten Repository aus, erzeugte Pipelines enthalten
  also genau die Steps, die ein lokales `cid plan generate` liefern würde.
