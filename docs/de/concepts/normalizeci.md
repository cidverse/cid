# CI-Normalisierung (normalizeci)

Jedes CI-System beschreibt den aktuellen Build anders: GitHub Actions hat `GITHUB_REF`, GitLab CI hat
`CI_COMMIT_REF_NAME`, ein lokaler Checkout hat nur git. [normalizeci](https://github.com/cidverse/normalizeci) macht
daraus einen einheitlichen Satz `NCI_*`-Variablen. CID und jede Action lesen nur diese Variablen, nie die des
CI-Systems selbst. Deshalb läuft derselbe Plan unverändert auf GitHub, GitLab oder einem Laptop.

```
GITHUB_* / CI_* / git ──► normalizeci ──► NCI_* ──► rules, actions, provenance, SBOM, release
```

## Unterstützte Umgebungen {#supported-environments}

normalizeci prüft die Umgebung der Reihe nach und nutzt den ersten Normalizer, der passt:

| Normalizer | Erkannt an |
| --- | --- |
| AppVeyor | `CI_SERVICE_NAME=appveyor` |
| Azure DevOps | `TF_BUILD=True` |
| CircleCI | `CIRCLECI=True` |
| GitHub Actions | `GITHUB_ACTIONS=true` |
| GitLab CI | `GITLAB_CI=true` |
| Lokales git | immer (Fallback): Werte stammen aus dem git-Repository im Projektverzeichnis |

Jeder Normalizer kombiniert die CI-Variablen mit Informationen aus dem lokalen git-Repository (Commit, Autor, Ref,
Status), sodass das Ergebnis vollständig ist, auch wenn das CI-System einen Wert nicht liefert.

## Variablen {#variables}

Alle Variablen sind Strings. `cid info` gibt die Werte für das aktuelle Repository aus.

### Service und Worker {#service-and-worker}

| Variable | Beschreibung |
| --- | --- |
| `NCI` | `true`, sobald die Umgebung normalisiert wurde |
| `NCI_VERSION` | Revision der normalizeci-Spezifikation |
| `NCI_SERVICE_NAME`, `NCI_SERVICE_SLUG` | CI-System, z. B. `GitHub Actions` / `github-actions`, `GitLab CI` / `gitlab-ci`, `Local Git Repository` / `local-git` |
| `NCI_WORKER_ID`, `NCI_WORKER_NAME`, `NCI_WORKER_TYPE`, `NCI_WORKER_VERSION` | Identität des Runners |
| `NCI_WORKER_OS`, `NCI_WORKER_ARCH` | Betriebssystem / Image und Architektur des Runners (z. B. `linux/amd64`) |

### Pipeline {#pipeline}

| Variable | Beschreibung |
| --- | --- |
| `NCI_PIPELINE_ID`, `NCI_PIPELINE_URL` | Pipeline-ID und URL |
| `NCI_PIPELINE_TRIGGER` | `cli`, `manual`, `push`, `trigger`, `api`, `schedule`, `merge_request`, `build`, `unknown` |
| `NCI_PIPELINE_STAGE_ID`, `NCI_PIPELINE_STAGE_NAME`, `NCI_PIPELINE_STAGE_SLUG` | aktuelle Stage |
| `NCI_PIPELINE_JOB_ID`, `NCI_PIPELINE_JOB_NAME`, `NCI_PIPELINE_JOB_SLUG`, `NCI_PIPELINE_JOB_STARTED_AT` | aktueller Job |
| `NCI_PIPELINE_ATTEMPT` | Nummer des Versuchs |
| `NCI_PIPELINE_CONFIG_FILE` | Pipeline-Konfigurationsdatei |
| `NCI_INPUT_*` | Pipeline-Inputs (z. B. Workflow-Dispatch-Inputs) |

### Repository {#repository}

| Variable | Beschreibung |
| --- | --- |
| `NCI_REPOSITORY_KIND` | Versionskontrollsystem (`git`) |
| `NCI_REPOSITORY_REMOTE` | Remote-URL, `local` ohne Remote |
| `NCI_REPOSITORY_HOST_SERVER`, `NCI_REPOSITORY_HOST_SERVER_SLUG` | z. B. `github.com` / `github-com` |
| `NCI_REPOSITORY_HOST_TYPE` | `github`, `gitlab`, ... |
| `NCI_REPOSITORY_STATUS` | `clean` oder `dirty` |

### Projekt {#project}

| Variable | Beschreibung |
| --- | --- |
| `NCI_PROJECT_ID` | Projekt-ID auf dem Host |
| `NCI_PROJECT_UID` | Host-Slug + ID, eindeutig über Hosts hinweg (z. B. `github-com-123456`) |
| `NCI_PROJECT_NAME`, `NCI_PROJECT_NAME_SLUG` | Projektname |
| `NCI_PROJECT_PATH`, `NCI_PROJECT_PATH_SLUG` | Namespace und Name, z. B. `cidverse/cid` |
| `NCI_PROJECT_NAMESPACE`, `NCI_PROJECT_NAMESPACE_SLUG` | Namespace |
| `NCI_PROJECT_DIR` | Projektverzeichnis im lokalen Dateisystem |
| `NCI_PROJECT_URL` | Web-URL des Projekts |
| `NCI_PROJECT_DEFAULT_BRANCH` | Default-Branch |
| `NCI_PROJECT_DESCRIPTION`, `NCI_PROJECT_TOPICS` | Beschreibung und Topics |
| `NCI_PROJECT_ISSUE_URL` | Link-Vorlage für Issues mit Platzhalter `{ID}` |
| `NCI_PROJECT_STARGAZERS`, `NCI_PROJECT_FORKS` | Anzahl Stars und Forks |
| `NCI_PROJECT_PAGES_URL` | GitHub- / GitLab-Pages-URL, verwendet für statische Sites |

### Commit {#commit}

| Variable | Beschreibung |
| --- | --- |
| `NCI_COMMIT_REF_TYPE` | `branch` oder `tag` |
| `NCI_COMMIT_REF_NAME`, `NCI_COMMIT_REF_SLUG` | Branch- oder Tag-Name |
| `NCI_COMMIT_REF_PATH` | Typ und Name, z. B. `branch/main`, `tag/v1.2.3` |
| `NCI_COMMIT_REF_VCS` | vollständige Ref, z. B. `refs/heads/main` |
| `NCI_COMMIT_REF_RELEASE` | Release-Version: Tag ohne führendes `v` (`1.2.3`), sonst aus dem Branch abgeleitet (`feature-abc`) |
| `NCI_COMMIT_HASH`, `NCI_COMMIT_HASH_SHORT` | Commit-Hash, die Kurzform hat 8 Zeichen |
| `NCI_COMMIT_AUTHOR_NAME`, `NCI_COMMIT_AUTHOR_EMAIL` | Autor |
| `NCI_COMMIT_COMMITTER_NAME`, `NCI_COMMIT_COMMITTER_EMAIL` | Committer |
| `NCI_COMMIT_TITLE`, `NCI_COMMIT_DESCRIPTION` | Commit-Nachricht |
| `NCI_COMMIT_COUNT` | Anzahl der Commits auf der Ref, nutzbar als Build-Nummer |
| `NCI_COMMIT_TIMESTAMP` | Commit-Zeitpunkt, UTC RFC 3339 (z. B. `2024-01-02T15:04:05Z`) |

### Merge Request {#merge-request}

Nur in Merge- / Pull-Request-Pipelines gesetzt.

| Variable | Beschreibung |
| --- | --- |
| `NCI_MERGE_REQUEST_ID`, `NCI_MERGE_REQUEST_TITLE` | ID und Titel des Merge Requests |
| `NCI_MERGE_REQUEST_SOURCE_BRANCH_NAME`, `NCI_MERGE_REQUEST_SOURCE_HASH` | Quell-Branch und Commit |
| `NCI_MERGE_REQUEST_TARGET_BRANCH_NAME`, `NCI_MERGE_REQUEST_TARGET_HASH` | Ziel-Branch und Commit |

### Flags {#flags}

| Variable | Beschreibung |
| --- | --- |
| `NCI_DEPLOY_FREEZE` | Deploy-Freeze ist aktiv |

### Projektdetails {#project-details}

Einige Projektwerte (Beschreibung, Topics, Default-Branch, Pages-URL) sind nicht Teil der CI-Umgebung. normalizeci holt
sie über die GitHub- / GitLab-API des Repository-Hosts, wenn möglich mit dem eigenen Token des Jobs:

| Host | Token, erster Treffer |
| --- | --- |
| GitHub | `<HOST>_TOKEN` (z. B. `GITHUB_COM_TOKEN`), `GITHUB_TOKEN` innerhalb von GitHub Actions für denselben Server, `GH_TOKEN` |
| GitLab | `<HOST>_TOKEN` (z. B. `GITLAB_COM_TOKEN`), `GITLAB_TOKEN`, `CI_JOB_TOKEN` innerhalb von GitLab CI für denselben Server |

Ohne Remote (`NCI_REPOSITORY_REMOTE=local`) findet keine Abfrage statt.

## Wie CID es nutzt {#how-cid-uses-it}

- **Umgebung**: CID normalisiert beim Aufbau seines Kontexts und behält vom Ergebnis nur die `NCI_*`-Keys. Darüber
  liegen `CID_CONVENTION_*`, die `env` aus `cid.yml` und, außerhalb von App-Renderings, eine `.env`-Datei im
  Arbeitsverzeichnis und die Prozessumgebung, siehe [Priorität der Umgebung](../configuration/project-config.md#environment-priority).
- **Regeln**: Die wichtigsten `NCI_*`-Variablen sind [Regelvariablen](rules.md#variables) auf oberster Ebene, alle
  stehen in der Map `ENV`, z. B. `NCI_COMMIT_REF_TYPE == "tag"`.
- **Actions**: Eine Action sieht immer `NCI_*`, zusätzlich nur die Variablen, die sie deklariert (`access.env`);
  Container-Actions bekommen denselben Satz über die REST-API.
- **Supply Chain**: Provenance, SBOM-Supplier und Erstellungszeit sowie Release-Metadaten werden aus `NCI_*`-Werten
  gebildet (z. B. macht `NCI_COMMIT_TIMESTAMP` SBOMs pro Commit reproduzierbar).
- **App-Renders**: `cid app-run` / `cid app-server` normalisieren im isolierten Modus: Nur `PATH` und `HOME` der
  Prozessumgebung werden übergeben, sodass der lokale git-Normalizer das geklonte Repository beschreibt und
  Server-Zugangsdaten nie in den Regelkontext gelangen.
