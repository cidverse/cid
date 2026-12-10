# Static Sites and Pages

Static site generators build a `docs` / `tar` artifact (the site root) in every workflow. The release workflow
deploys it to GitHub Pages or GitLab Pages.

## Base URL

Site generators need the public URL at build time. Both builders resolve it the same way:

1. `CID_SITE_URL`: set it for custom domains.
2. `NCI_PROJECT_PAGES_URL`: the project's Pages URL, provided by normalizeci (on GitLab `CI_PAGES_URL`, which
   includes the unique domain, e.g. `https://my-site-948da8.gitlab.io/`).
3. Neither set (e.g. locally): no override, the generator's own config applies.

The URL overrides the `baseURL` / `base` of the site config. Sites with a custom domain therefore need `CID_SITE_URL`.

## hugo-build

| | |
| --- | --- |
| Runs when | `MODULE_BUILD_SYSTEM == "hugo"` |
| Stage | build |
| Tools | `hugo` |
| Output | `docs` / `tar` |
| Network | `cdn.jsdelivr.net` (GET / HEAD on `/npm/**`, `/gh/**`) |

Runs `hugo --gc --minify --source <module> --destination <tmp> --baseURL <site url>`.

- Themes may fetch assets at build time (`resources.GetRemote`, e.g. hextra's FlexSearch). Only jsdelivr is allowed;
  other hosts and Hugo modules (`proxy.golang.org`, `github.com`) are blocked by the
  [egress filter](../security/egress-filter.md). Vendor themes as git submodules or with `hugo mod vendor`.
- `HUGO_SECURITY_HTTP_URLS` is set to a domain-names-only policy: Hugo rejects connections to non-public addresses
  with its default policy, which includes the synthetic addresses of the egress filter.

## rspress-build

| | |
| --- | --- |
| Runs when | `MODULE_BUILD_SYSTEM == "rspress"` |
| Stage | build |
| Tools | `rspress` (`ghcr.io/cidverse/rspress`), `npm` |
| Output | `docs` / `tar` |
| Network | npm registry (read only, [mirror](../app/operator-config.md) aware) |

Installs dependencies if the module has a `package.json` (plugins / themes imported by the config; `npm ci` with a
lockfile, otherwise `npm install`), then runs `rspress build --base <path of the site url>` and stores `doc_build`.
A custom `outDir` is not supported.

## github-pages-publish

| | |
| --- | --- |
| Runs when | release workflow, repository on GitHub, project has a `hugo` / `rspress` module |
| Stage | publish |
| Input | `docs` / `tar` |
| Output | `pages` / `tar` |
| Resources | `pages` (`pages: write`, `id-token: write`) |

Stores the site as `artifact.tar`. The generated job uploads it as the `github-pages-<run attempt>` artifact (re-runs
keep the artifacts of earlier attempts) and deploys it with `actions/deploy-pages` in the `github-pages` environment.

**Repository setup (once):**

1. Settings → Pages → Build and deployment → Source: **GitHub Actions**. This also creates the `github-pages`
   environment.
2. Settings → Environments → `github-pages` → Deployment branches and tags → **Add deployment branch or tag rule**:
   type **Tag**, pattern `v*`. By default the environment only allows the default branch, and tag deployments fail
   with `Tag "v1.2.3" is not allowed to deploy to github-pages due to environment protection rules`.

   Via API: `POST /repos/{owner}/{repo}/environments/github-pages/deployment-branch-policies` with
   `{"name": "v*", "type": "tag"}`.

## gitlab-pages-publish

| | |
| --- | --- |
| Runs when | release workflow, repository on GitLab, project has a `hugo` / `rspress` module |
| Stage | publish |
| Input | `docs` / `tar` |
| Output | `pages` / `tar` (extracted) |

Extracts the site into the job artifacts. The generated job sets `pages: publish: .dist/<slug>/pages/tar/public`, so
GitLab deploys it when the job succeeds. Requires GitLab 17.9 or newer.

**Project setup:** none. Pages must be enabled for the project (default on gitlab.com). Pages settings (unique
domain, access control) only change the URL, which the next pipeline picks up via `CI_PAGES_URL`.

## Variables

| Variable | Description |
| --- | --- |
| `CID_SITE_URL` | public base URL of the site, overrides the detected Pages URL |
| `CID_PAGES_MODULE` | module slug to deploy, required if several modules build a site |

Each release replaces the deployed site. Branch builds build the site, but don't deploy it.
