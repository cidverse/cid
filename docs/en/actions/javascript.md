# JavaScript (npm)

Applies to modules with `MODULE_BUILD_SYSTEM == "npm"` (a `package.json`). Dependencies are installed with `npm ci` when
a `package-lock.json` / `npm-shrinkwrap.json` exists, otherwise `npm install`. The npm registry can be replaced by a
[registry mirror](../app/operator-config.md).

## npm-build

| | |
| --- | --- |
| Stage | build |
| Tools | `npm` |

Installs dependencies and runs `npm run build`.

## npm-test

| | |
| --- | --- |
| Stage | test |
| Tools | `npm` |
| Output | `report`: `junit`, `cobertura` |

Installs dependencies and runs `npm test`.

## npm-lint

| | |
| --- | --- |
| Stage | lint |
| Tools | `npm` |
| Output | `report`: `sarif` |

Installs dependencies and runs `npm run lint`.

## rspress-build

See [Static sites and Pages](static-sites.md#rspress-build).
