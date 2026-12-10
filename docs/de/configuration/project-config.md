# Projektkonfiguration (`cid.yml`)

Ein Repository kann eine `cid.yml` im Root enthalten. Sie wird über die eingebetteten Standardwerte gelegt
(`pkg/core/config/files/cid-main.yaml`, `cid-tools.yaml`). Werte lassen sich außerdem über Umgebungsvariablen mit dem
Präfix `CID_` überschreiben (configor).

```yaml
# tool version constraints for `cid x`
dependencies:
  go: ">= 1.22.0"

# project conventions
conventions:
  branching: GitFlow
  commit: ConventionalCommits

# environment for every action (lowest priority, see below)
env:
  SOME_SETTING: value
  SOME_SECRET: ENC[pgp:...]

# allowed executable candidate types
command-execution-types:
  - exec
  - container
  - nix-store

# additional host tools
localtools:
  - binary: ["docker"]
    lookup:
      - key: PATH
        version: 0.0.0
```

## Keys {#keys}

| Key | Standard | Beschreibung |
| --- | --- | --- |
| `dependencies` | `{}` | Versions-Constraints pro Tool, verwendet von `cid x` bei der Wahl eines Executables |
| `conventions.branching` | `GitFlow` | Branching-Modell, verfügbar als `CID_CONVENTION_BRANCHING` |
| `conventions.commit` | `ConventionalCommits` | Commit-Konvention, verfügbar als `CID_CONVENTION_COMMIT` |
| `env` | `{}` | Umgebungsvariablen für Actions |
| `command-execution-types` | `exec`, `container`, `nix-store` | welche [Kandidatentypen](../concepts/executables.md) Tools ausführen dürfen |
| `localtools` | `docker`, `podman` | Regeln zur Suche von Host-Executables im `PATH` |
| `catalog_sources`, `registry` | – | intern: geladene Kataloge (von CID gesetzt) |

## Was `cid.yml` nicht kann {#what-cidyml-cant-do}

- Projekte können den Workflow (Stages, Actions) oder die erzeugte CI-Konfiguration nicht über `cid.yml` ändern. Der
  Generator liest seine Einstellungen aus den **CI/CD-Variablen** des Projekts (z. B. `CID_RUNNER_TAGS`,
  `CID_AUTO_MERGE_AFTER`, `CID_EGRESS_FILTER`), siehe
  [Umgebungsvariablen](environment-variables.md#generator-settings).
- Einstellungen, die Projekte nicht überschreiben dürfen (Registry-Mirrors), liegen in der
  [App-Konfiguration](../app/operator-config.md).

## Priorität der Umgebung {#environment-priority}

Für einen lokalen oder CI-Lauf wird die Action-Umgebung aufgebaut aus (höchste Priorität zuerst):

1. Prozessumgebung (ohne Shell-Interna wie `PATH`, `HOME`, `PWD`),
2. `.env` im Arbeitsverzeichnis,
3. `env:` aus `cid.yml`,
4. normalisierte CI-Variablen (`NCI_*`) und `CID_CONVENTION_*`.

App-Renders (`app-run`, `app-server`) ignorieren die Prozessumgebung und `.env`, sodass Server-Zugangsdaten nie in die
Regeln eines Projekts gelangen.
