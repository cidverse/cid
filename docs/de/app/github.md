# GitHub Actions

CID rendert eine Workflow-Datei pro Workflow-Typ: `.github/workflows/cid-<workflow>.yml`.

## Aufbau des Workflows {#workflow-structure}

- **Auslöser** aus der [Workflow-Konfiguration](index.md#workflow-configuration): `workflow_dispatch` (mit einem
  Input `loglevel`), `push` (Branches / Tags), `pull_request`, `schedule`.
- **Concurrency**: ein Lauf pro Workflow und Ref; ein neuer Lauf bricht den laufenden ab.
- **Berechtigungen auf oberster Ebene**: alles `none` außer `actions: read` und `contents: read`.
- **Ein Job pro Step**: Job-Key = Step-Slug, `needs` = die Abhängigkeiten des Steps, optional `environment`.

Jeder Job:

1. **Harden Runner** ([step-security/harden-runner](https://github.com/step-security/harden-runner)) mit
   `egress-policy: block` und `allowed-endpoints` = Netzwerkzugriffe des Steps plus die GitHub-Allowlist (GitHub,
   ghcr.io, Keyserver, ...).
2. **Checkout** mit vollständiger Historie und Tags, `persist-credentials: false`.
3. **Prepare Tooling**: `.cid/scripts/install.sh` installiert das fixierte, geprüfte CID-Release.
4. **Download Inputs > \<producer\>** für jeden Step, dessen Artefakte er konsumiert.
5. **Action**: `cid plan execute --state-file .cid/state-github.json --state-wf-name <wf> --step <slug>` mit der
   Umgebung des Steps (siehe unten).
6. **Upload Outputs**: `.dist/<slug>/` als Artefakt `<slug>-<run-id>`, 1 Tag aufbewahrt.

Alle Actions von Drittanbietern sind per Commit-Hash fixiert.

## Job-Berechtigungen {#job-permissions}

Die Scopes von `GITHUB_TOKEN` werden pro Job berechnet:

| Scope | Stufe | Wann |
| --- | --- | --- |
| `actions`, `contents` | read | immer |
| `id-token` | write | nicht bei Pull Requests (Provenance / schlüssellose Signierung) |
| `contents` | write | Action braucht `releases` (nicht bei Pull Requests) |
| `packages` | write | Action braucht `packages` oder eine Repository-URL-Variable zeigt auf GitHub Packages (`*.pkg.github.com`) (nicht bei Pull Requests) |
| `security-events` | write | Action braucht `security-events` (SARIF-Upload; nicht bei Pull Requests) |
| `attestations` | write | Action braucht `attestations` (nicht bei Pull Requests) |
| `pages` | write | Action braucht `pages` (nicht bei Pull Requests) |

Pull-Request-Läufe bekommen nie Schreib-Scopes.

## Umgebung eines Jobs {#environment-of-a-job}

`CID_WORKFLOW`, `CID_LOGLEVEL`, `GITHUB_TOKEN` und jede Variable, die die Action deklariert, siehe
[Umgebungsvariablen](../configuration/environment-variables.md#action-environment). Vom Runner bereitgestellte
Variablen (z. B. `GITHUB_WORKFLOW_REF`) sind als Pattern deklariert, damit sie nicht überschrieben werden.

## Environments {#environments}

Steps sind an GitHub-Environments gebunden (`environment: name:`), sodass Secrets, Schutzregeln und Freigaben der
Environments greifen: Main- / Release- / Nightly-Steps, die Variablen des Environments `main` / `release` / `nightly` verwenden,
Deploy-Steps von Deployment-Modulen (Environment mit dem Namen des Moduls) und Steps, die pro Environment mit dem Muster
des Workflows geplant werden (`release-.*`, `pr-.*`, `nightly-.*`). Empfohlene Einrichtung:
[Geschützte Environments](../security/environments.md#github), Repository-Einstellungen:
[GitHub-Repository absichern](../security/github.md).

Pages-Deployments (`github-pages-publish`) laufen immer im Environment `github-pages`: Der Job lädt die Site als
Artefakt `github-pages-<run attempt>` hoch und führt `actions/deploy-pages` aus. Das Repository braucht die
Pages-Quelle **GitHub Actions** und eine Tag-Regel `v*` am Environment `github-pages`, siehe
[Statische Sites und Pages](../actions/static-sites.md#github-pages-publish).
