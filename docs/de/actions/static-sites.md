# Statische Sites und Pages

Generatoren für statische Sites bauen in jedem Workflow ein `docs` / `tar`-Artefakt (das Site-Root). Der
Release-Workflow veröffentlicht es auf GitHub Pages oder GitLab Pages.

## Basis-URL {#base-url}

Site-Generatoren brauchen die öffentliche URL zur Build-Zeit. Beide Builder ermitteln sie auf dieselbe Weise:

1. `CID_SITE_URL`: setze sie für eigene Domains.
2. `NCI_PROJECT_PAGES_URL`: die Pages-URL des Projekts, bereitgestellt von normalizeci (auf GitLab `CI_PAGES_URL`, das
   die Unique Domain enthält, z. B. `https://my-site-948da8.gitlab.io/`).
3. Keine von beiden gesetzt (z. B. lokal): keine Überschreibung, es gilt die Konfiguration des Generators.

Die URL überschreibt `baseURL` / `base` der Site-Konfiguration. Sites mit eigener Domain brauchen daher
`CID_SITE_URL`.

## hugo-build {#hugo-build}

| | |
| --- | --- |
| Läuft, wenn | `MODULE_BUILD_SYSTEM == "hugo"` |
| Stage | build |
| Tools | `hugo` |
| Output | `docs` / `tar` |
| Netzwerk | `cdn.jsdelivr.net` (GET / HEAD auf `/npm/**`, `/gh/**`) |

Führt `hugo --gc --minify --source <module> --destination <tmp> --baseURL <site url>` aus.

- Themes können zur Build-Zeit Assets laden (`resources.GetRemote`, z. B. FlexSearch von hextra). Nur jsdelivr ist
  erlaubt; andere Hosts und Hugo-Module (`proxy.golang.org`, `github.com`) werden vom
  [Egress-Filter](../security/egress-filter.md) blockiert. Binde Themes als git-Submodule oder mit `hugo mod vendor`
  ein.
- `HUGO_SECURITY_HTTP_URLS` wird auf eine Policy gesetzt, die nur Domainnamen erlaubt: Mit seiner Standard-Policy
  lehnt Hugo Verbindungen zu nicht-öffentlichen Adressen ab, wozu auch die synthetischen Adressen des Egress-Filters
  gehören.

## rspress-build {#rspress-build}

| | |
| --- | --- |
| Läuft, wenn | `MODULE_BUILD_SYSTEM == "rspress"` |
| Stage | build |
| Tools | `rspress` (`ghcr.io/cidverse/rspress`), `npm` |
| Output | `docs` / `tar` |
| Netzwerk | npm-Registry (nur lesend, unterstützt [Mirrors](../app/operator-config.md)) |

Installiert Abhängigkeiten, wenn das Modul eine `package.json` hat (von der Konfiguration importierte Plugins / Themes;
`npm ci` mit Lockfile, sonst `npm install`), führt dann `rspress build --base <path of the site url>` aus und speichert
`doc_build`. Ein eigenes `outDir` wird nicht unterstützt.

## github-pages-publish {#github-pages-publish}

| | |
| --- | --- |
| Läuft, wenn | Release-Workflow, Repository auf GitHub, Projekt hat ein `hugo`- / `rspress`-Modul |
| Stage | publish |
| Input | `docs` / `tar` |
| Output | `pages` / `tar` |
| Ressourcen | `pages` (`pages: write`, `id-token: write`) |

Speichert die Site als `artifact.tar`. Der erzeugte Job lädt sie als Artefakt `github-pages-<run attempt>` hoch
(erneute Läufe behalten die Artefakte früherer Versuche) und veröffentlicht sie mit `actions/deploy-pages` im
Environment `github-pages`.

**Einrichtung des Repositorys (einmalig):**

1. Settings → Pages → Build and deployment → Source: **GitHub Actions**. Das legt auch das Environment `github-pages`
   an.
2. Settings → Environments → `github-pages` → Deployment branches and tags → **Add deployment branch or tag rule**:
   Typ **Tag**, Muster `v*`. Standardmäßig erlaubt das Environment nur den Default-Branch, und Tag-Deployments
   scheitern mit `Tag "v1.2.3" is not allowed to deploy to github-pages due to environment protection rules`.

   Per API: `POST /repos/{owner}/{repo}/environments/github-pages/deployment-branch-policies` mit
   `{"name": "v*", "type": "tag"}`.

## gitlab-pages-publish {#gitlab-pages-publish}

| | |
| --- | --- |
| Läuft, wenn | Release-Workflow, Repository auf GitLab, Projekt hat ein `hugo`- / `rspress`-Modul |
| Stage | publish |
| Input | `docs` / `tar` |
| Output | `pages` / `tar` (entpackt) |

Entpackt die Site in die Job-Artefakte. Der erzeugte Job setzt `pages: publish: .dist/<slug>/pages/tar/public`, sodass
GitLab sie veröffentlicht, wenn der Job erfolgreich ist. Erfordert GitLab 17.9 oder neuer.

**Einrichtung des Projekts:** keine. Pages muss für das Projekt aktiviert sein (Standard auf gitlab.com).
Pages-Einstellungen (Unique Domain, Zugriffskontrolle) ändern nur die URL, die die nächste Pipeline über
`CI_PAGES_URL` übernimmt.

## Variablen {#variables}

| Variable | Beschreibung |
| --- | --- |
| `CID_SITE_URL` | öffentliche Basis-URL der Site, überschreibt die erkannte Pages-URL |
| `CID_PAGES_MODULE` | Slug des zu veröffentlichenden Moduls, erforderlich, wenn mehrere Module eine Site bauen |

Jedes Release ersetzt die veröffentlichte Site. Branch-Builds bauen die Site, veröffentlichen sie aber nicht.
