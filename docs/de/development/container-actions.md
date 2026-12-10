# Container-Actions und die REST-API

Container-Actions (`type: container`) laufen in einem Image und nutzen die REST-API von CID für alles, was den
CID-Kontext braucht: Umgebung, Module, Dateien, Befehle, VCS-Daten und Artefakte. Sie stammen aus
[Katalogen](../cli/index.md#catalog).

## Definition im Katalog {#catalog-definition}

```yaml
actions:
  - repository: my-catalog
    uri: my-catalog/my-action
    type: container
    version: 1.0.0
    container:
      image: ghcr.io/example/my-action:1.0.0
      digest: sha256:...          # filled by `cid catalog process`, execution is pinned to it
      command: /my-action
    metadata:
      name: my-action
      description: Does something useful.
      category: sast
      scope: project              # or module
      rules:
        - expression: NCI_COMMIT_REF_TYPE == "branch"
      access:
        env:
          - name: MY_TOKEN
            secret: true
        network:
          - host: api.example.com:443
      output:
        artifacts:
          - type: report
            format: sarif
```

Die Metadaten haben dieselben Felder wie bei eingebauten Actions (siehe
[Pipeline-Modell](../concepts/pipeline-model.md#actions)).

## Laufzeit {#runtime}

Der Container-Executor:

- startet die API für den Step auf einem **Unix-Socket**, eingehängt unter `/cid/socket/cid.socket`
  (`CID_API_SOCKET`); auf Windows-Hosts nutzt er stattdessen einen HTTP-Port (`CID_API_ADDR`, z. B.
  `http://host.docker.internal:<port>`),
- schützt die API mit einem Secret pro Lauf, übergeben als `CID_API_SECRET` (`Authorization: Bearer <secret>`
  senden),
- hängt Projektverzeichnis und temporäres Verzeichnis, CA-Zertifikate und, unter dem Egress-Filter, die
  Inspection-CA ein,
- setzt die Mirror-Umgebung des Steps (`GOPROXY`, `NPM_CONFIG_REGISTRY`, ...),
- hält den Image-Digest im Audit-Log des Steps fest.

## Endpunkte {#endpoints}

Die API ist in `pkg/core/restapi/openapi.yaml` spezifiziert.

| Endpunkt | Methode | Zweck |
| --- | --- | --- |
| `/v1/health` | GET | Health-Check |
| `/v1/log` | POST | eine Nachricht protokollieren |
| `/v1/job/project-action-data` | GET | vollständiger Kontext einer Action mit Projekt-Scope |
| `/v1/job/module-action-data` | GET | vollständiger Kontext einer Action mit Modul-Scope |
| `/v1/job/config` | GET | Action-Konfiguration |
| `/v1/job/env` | GET | Umgebung (`NCI_*` + deklarierte Variablen) |
| `/v1/job/module` | GET | aktuelles Modul (nur Modul-Scope) |
| `/v1/job/deployment` | GET | Deployment-Details für Deployment-Jobs |
| `/v1/repoanalyzer/module` | GET | alle Module |
| `/v1/vcs/commit`, `/v1/vcs/commit/{id}` | GET | Commits |
| `/v1/vcs/tag`, `/v1/vcs/release` | GET | Tags, Releases |
| `/v1/vcs/diff` | GET | Diff zwischen zwei Referenzen |
| `/files/list`, `/files/read` | GET | Dateien auflisten / lesen |
| `/files/write` | POST | eine Datei schreiben |
| `/artifact` | GET / POST | Artefakte auflisten / hochladen |
| `/artifact/download` | GET | ein Artefakt herunterladen |
| `/v1/command/execute` | POST | einen Befehl mit der Executable-Auswahl von CID ausführen |

## Lokal entwickeln {#developing-locally}

```bash
cid api --type socket --socket cid.socket --secret dev
cid api --type http --listen localhost:7400 --secret dev
```

stellt dieselbe API für das aktuelle Repository bereit, sodass eine Action außerhalb einer Pipeline entwickelt werden
kann.
