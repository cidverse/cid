# JavaScript (npm)

Gilt für Module mit `MODULE_BUILD_SYSTEM == "npm"` (eine `package.json`). Abhängigkeiten werden mit `npm ci`
installiert, wenn eine `package-lock.json` / `npm-shrinkwrap.json` existiert, sonst mit `npm install`. Die
npm-Registry kann durch einen [Registry-Mirror](../app/operator-config.md) ersetzt werden.

## npm-build {#npm-build}

| | |
| --- | --- |
| Stage | build |
| Tools | `npm` |

Installiert Abhängigkeiten und führt `npm run build` aus.

## npm-test {#npm-test}

| | |
| --- | --- |
| Stage | test |
| Tools | `npm` |
| Output | `report`: `junit`, `cobertura` |

Installiert Abhängigkeiten und führt `npm test` aus.

## npm-lint {#npm-lint}

| | |
| --- | --- |
| Stage | lint |
| Tools | `npm` |
| Output | `report`: `sarif` |

Installiert Abhängigkeiten und führt `npm run lint` aus.

## rspress-build {#rspress-build}

Siehe [Statische Sites und Pages](static-sites.md#rspress-build).
