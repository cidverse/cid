# CID lokal ausführen

Die meisten Projekte rufen `cid` nie direkt auf: Die [App](../app/index.md) erzeugt die Pipelines, und jeder Job führt
`cid` selbst aus. Nutze die CLI, um zu sehen, was CID für ein Repository tun würde, um einen Step auf deinem Rechner zu
debuggen oder um Actions zu entwickeln.

## Installation {#install}

CID ist ein einzelnes statisches Binary. Releases werden auf GitHub veröffentlicht
(`https://github.com/cidverse/cid/releases`), mit SHA-256-Checksumme und GPG-Signatur (`linux_amd64`,
`linux_amd64.sha256`, `linux_amd64.asc`).

Aus dem Quellcode:

```bash
go install github.com/cidverse/cid@latest
```

Erzeugte Pipelines installieren CID selbst mit `.cid/scripts/install.sh <version> <sha256> <gpg-fingerprint>`, das
Checksumme und Signatur prüft, bevor es das Binary installiert. Um Releases von einem Mirror statt von GitHub
herunterzuladen, konfiguriere einen [`cid`-Mirror](../app/operator-config.md#registry-mirrors) in der Operator-Konfiguration.

## Voraussetzungen {#requirements}

- Ein git-Repository: CID liest Branch-, Tag- und Commit-Informationen aus git und aus dem CI-System (siehe
  [CI-Normalisierung](../concepts/normalizeci.md#variables)).
- Die Tools der Actions, die du ausführst, entweder im `PATH` oder über eine Container-Runtime (`docker` / `podman`).
  Siehe [Executables](../concepts/executables.md).

## Erste Schritte {#first-steps}

Führe diese Befehle im Root eines Repositorys aus:

```bash
cid info                    # project information: modules, env, ... (see `cid info --help` for exclusions)
cid module list             # detected modules and their build systems
cid action list             # every action in the catalog
cid plan generate           # the plan cid would run, as JSON
cid plan execute            # run the whole plan
```

Nur einen Teil des Plans ausführen:

```bash
cid plan execute --stage build                 # one stage
cid plan execute --step go-build-cid           # one step, by id or slug (dependencies are NOT run first)
cid action run go-test                         # one action, for every matching module
cid action run go-test -m cid                  # one action, limited to a module
```

Einen beliebigen Befehl im Projektkontext ausführen (Tool aus den konfigurierten Executables gewählt, z. B. ein
Container):

```bash
cid x -- go version
cid x -c ">= 1.22.0" -- go version
```

## Lokal vs. CI {#local-vs-ci}

Lokal ist der Workflow-Typ (`CID_WORKFLOW_TYPE`) leer. Regeln, die einen bestimmten Workflow-Typ verlangen, treffen
daher nicht zu: Reine Release-Steps (SBOMs, Signierung, Release-Veröffentlichung), die Stage `publish` und die Stage
`deploy` werden nicht geplant. Die Stage `lint` läuft (ihre Regel ist `CID_WORKFLOW_TYPE != "release"`).

In CI führen erzeugte Jobs einen Plan aus, der beim Rendern der Pipeline gespeichert wurde:

```bash
cid plan execute --state-file .cid/state-github.json --state-wf-name main --step <slug>
```

Ohne `--state-file` / `--state-wf-name` / `--plan-env` erzeugt `plan execute` einen neuen Plan aus dem aktuellen Code
und Repository-Zustand. Das ist praktisch, um Änderungen an Actions lokal zu testen.

## Einen CI-Job nachstellen {#reproducing-a-ci-job}

Um einen fehlgeschlagenen Job zu debuggen, führ den Plan aus, den der Job ausgeführt hat, statt eines neuen:

1. Check den Commit der fehlgeschlagenen Pipeline aus. Die committete `.cid/state-<provider>.json` enthält den Plan
   jedes Workflows.
2. Kopier den Befehl `cid plan execute` aus dem Job-Log (GitHub: der Step `Action - <step>`) und führ ihn mit
   höherem Log-Level aus:

   ```bash
   cid --log-level debug plan execute --state-file .cid/state-github.json --state-wf-name release --step <slug>
   ```

   Die Workflow-Keys sind `main`, `release`, `pull-request` und `nightly`.
3. Verarbeitet der Step Artefakte früherer Steps, führ diese zuerst aus: `--step` ist wiederholbar, und die gewählten
   Steps laufen in Abhängigkeitsreihenfolge. Die Ergebnisse landen wie in CI in `.dist/<step-slug>/`.
4. Setz die Variablen, die die Action deklariert (Tokens, Repository-URLs), in der Shell oder in einer `.env`-Datei;
   lokal stellt sie niemand bereit. Die Seite der Action im [Katalog](../actions/index.md) listet sie auf.

Vom Server gerenderte GitLab-Pipelines haben keine committete State-Datei. Lad sie vom Server
(`/v1/gitlab/<project_id>/<source>/<ref>/state-gitlab.json`, siehe [Endpunkte](../app/server-gitlab.md#endpoints))
und übergib sie als `--state-file`.

## Nächste Schritte {#next-steps}

- [CLI-Referenz](index.md): alle Befehle und Flags
- [Pipeline-Modell](../concepts/pipeline-model.md): wie ein Plan entsteht
- [Action-Katalog](../actions/index.md): was für dein Build-System läuft
