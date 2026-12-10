# Development

This section is for people who change CID itself: its actions, the planner, the runtime or the workflow generator.

| Page | Content |
| --- | --- |
| [Architecture](architecture.md) | how the runtime and the generator fit together, data flow, where code lives |
| [Writing builtin actions](builtin-actions.md) | adding or changing a Go action inside CID |

`AGENTS.md` in the repository root has a condensed version of this documentation for coding agents.

## Prerequisites

- Go, in the version from `go.mod`.
- `docker` or `podman` to run actions whose tools aren't installed on the host (see
  [Executables](../concepts/executables.md)).
- Node.js 20.19 or newer, only for building this documentation.

## Build and test

```bash
go build ./...
go test ./...
go vet ./...
gofmt -l .        # should print nothing
```

When changing workflow generation, run at least:

```bash
go test ./pkg/app/appgithub/ ./pkg/app/appgitlab/ ./pkg/builtin/builtinaction/...
```

## Trying changes locally

```bash
go run app.go plan generate
go run app.go plan execute --step <step-id-or-slug>
```

Without `--state-file` / `--state-wf-name` the plan is generated from the current code, not from the committed
`.cid/state-*.json`.

## Generated files

Don't edit these by hand:

| File | Produced by |
| --- | --- |
| `.github/workflows/cid-*.yml`, `.gitlab-ci.yml`, `.cid/**` | the App (this repository uses its own generator) |
| `pkg/builtin/builtincatalog/files/cid-index.json` | `go run app.go catalog process -i pkg/builtin/builtincatalog/files` |
| `pkg/core/actionsdk/mocks.go` | `mockery` (`.mockery.yml`) |

CI behavior is defined by the generator templates (`pkg/app/app{github,gitlab}/templates`) and action metadata, not by
the checked-in CI files. GitHub Action versions / hashes (`pkg/app/appgithub/constant.go`) and GitLab image pins
(`pkg/app/appgitlab/constant.go`) are updated by Renovate.

## Documentation

This `docs/` directory is an [Rspress](https://rspress.rs/) site (`rspress.config.ts`, content root is `docs/` itself),
built by the `rspress-build` action and published as GitHub / GitLab Pages in release workflows.

The site is available in English (`docs/en/`, served without prefix) and German (`docs/de/`, served under `/de/`).
Both trees have the same files and heading structure. `llms.txt` / `llms-full.txt` at the site root are English;
the German variants are under `/de/`.

- One `index.md` per section, relative links only. Keep paths of code references in backticks rather than links,
  because links outside `docs/` won't resolve in the site.
- Update the docs in the same change as the code they describe, in both languages. A new page needs a German
  translation and an entry in both `_meta.json` files.
- German headings keep the English anchor as custom id (`## Signierung {#signing}`), so `#anchor` links and the
  language switch work the same in both trees.
- Page titles (`# ...`) and sidebar / nav labels use Title Case (`Secret Management`); section headings use sentence case.
- Write the product name as **CID** in prose; lowercase `cid` only in code spans (commands, file names, identifiers).
- Pages are compiled as MDX: wrap `<placeholders>` and `{braces}` in code spans or escape them.
- Top navigation is `_nav.json`, sidebar order is `_meta.json` (root and one per section, per language); add new
  pages there. German `activeMatch` patterns include the `/de` prefix.

```bash
cd docs
npm install
npm run dev      # http://localhost:3000
npm run build    # ./doc_build
```
