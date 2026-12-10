# Entwicklung

Dieser Abschnitt richtet sich an alle, die CID selbst ändern: seine Actions, den Planer, die Laufzeit oder den
Workflow-Generator.

| Seite | Inhalt |
| --- | --- |
| [Architektur](architecture.md) | wie Laufzeit und Generator zusammenspielen, Datenfluss, wo der Code liegt |
| [Eingebaute Actions schreiben](builtin-actions.md) | eine Go-Action in CID hinzufügen oder ändern |

`AGENTS.md` im Root des Repositorys enthält eine verdichtete Fassung dieser Dokumentation für Coding-Agents.

## Voraussetzungen {#prerequisites}

- Go in der Version aus `go.mod`.
- `docker` oder `podman`, um Actions auszuführen, deren Tools nicht auf dem Host installiert sind (siehe
  [Executables](../concepts/executables.md)).
- Node.js 20.19 oder neuer, nur zum Bauen dieser Dokumentation.

## Bauen und testen {#build-and-test}

```bash
go build ./...
go test ./...
go vet ./...
gofmt -l .        # should print nothing
```

Bei Änderungen an der Workflow-Erzeugung mindestens ausführen:

```bash
go test ./pkg/app/appgithub/ ./pkg/app/appgitlab/ ./pkg/builtin/builtinaction/...
```

## Änderungen lokal ausprobieren {#trying-changes-locally}

```bash
go run app.go plan generate
go run app.go plan execute --step <step-id-or-slug>
```

Ohne `--state-file` / `--state-wf-name` wird der Plan aus dem aktuellen Code erzeugt, nicht aus der committeten
`.cid/state-*.json`.

## Erzeugte Dateien {#generated-files}

Diese nicht von Hand bearbeiten:

| Datei | Erzeugt von |
| --- | --- |
| `.github/workflows/cid-*.yml`, `.gitlab-ci.yml`, `.cid/**` | der App (dieses Repository nutzt seinen eigenen Generator) |
| `pkg/builtin/builtincatalog/files/cid-index.json` | `go run app.go catalog process -i pkg/builtin/builtincatalog/files` |
| `pkg/core/actionsdk/mocks.go` | `mockery` (`.mockery.yml`) |

Das CI-Verhalten wird durch die Generator-Templates (`pkg/app/app{github,gitlab}/templates`) und die Action-Metadaten
bestimmt, nicht durch die eingecheckten CI-Dateien. Versionen / Hashes der GitHub Actions
(`pkg/app/appgithub/constant.go`) und GitLab-Image-Pins (`pkg/app/appgitlab/constant.go`) werden von Renovate
aktualisiert.

## Dokumentation {#documentation}

Dieses `docs/`-Verzeichnis ist eine [Rspress](https://rspress.rs/)-Site (`rspress.config.ts`, das Content-Root ist
`docs/` selbst), gebaut von der Action `rspress-build` und in Release-Workflows als GitHub / GitLab Pages
veröffentlicht.

Die Site gibt es auf Englisch (`docs/en/`, ohne Präfix ausgeliefert) und Deutsch (`docs/de/`, unter `/de/`
ausgeliefert). Beide Bäume haben dieselben Dateien und dieselbe Überschriftenstruktur. `llms.txt` / `llms-full.txt` im
Root der Site sind englisch; die deutschen Varianten liegen unter `/de/`.

- Ein `index.md` pro Abschnitt, nur relative Links. Pfade in Code-Referenzen in Backticks statt als Links schreiben,
  weil Links außerhalb von `docs/` in der Site nicht aufgelöst werden.
- Die Doku in derselben Änderung wie den beschriebenen Code aktualisieren, in beiden Sprachen. Eine neue Seite braucht
  eine deutsche Übersetzung und einen Eintrag in beiden `_meta.json`-Dateien.
- Deutsche Überschriften behalten den englischen Anker als eigene ID (`## Signierung {#signing}`), damit
  `#anchor`-Links und der Sprachwechsel in beiden Bäumen gleich funktionieren.
- Seitentitel (`# ...`) und Sidebar- / Nav-Beschriftungen nutzen im Englischen Title Case (`Secret Management`);
  Abschnittsüberschriften nutzen Sentence Case.
- Schreib den Produktnamen im Fließtext als **CID**; kleingeschriebenes `cid` nur in Code-Spans (Befehle, Dateinamen,
  Bezeichner).
- Seiten werden als MDX kompiliert: `<placeholders>` und `{braces}` in Code-Spans setzen oder escapen.
- Die obere Navigation ist `_nav.json`, die Sidebar-Reihenfolge `_meta.json` (Root und eine pro Abschnitt, pro
  Sprache); neue Seiten dort eintragen. Deutsche `activeMatch`-Muster enthalten das Präfix `/de`.

```bash
cd docs
npm install
npm run dev      # http://localhost:3000
npm run build    # ./doc_build
```
