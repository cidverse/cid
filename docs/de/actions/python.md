# Python (Poetry, uv)

Gilt für `pyproject.toml`-Module: `MODULE_BUILD_SYSTEM == "pyproject-poetry"` oder `"pyproject-uv"`. PyPI kann für uv
durch einen [Registry-Mirror](../app/operator-config.md) ersetzt werden; Poetry kann den Mirror nicht nutzen und behält
direkten Zugriff.

## poetry-build {#poetry-build}

| | |
| --- | --- |
| Stage | build |
| Tools | `poetry` |

Führt `poetry install` und `poetry build` aus.

## poetry-test {#poetry-test}

| | |
| --- | --- |
| Stage | test |
| Tools | `poetry` |
| Output | `report`: `junit`, `cobertura` |

Führt `poetry install` und `poetry run pytest -v --junit-xml=...` aus, mit Coverage (`--cov --cov-report xml:...`), wenn
`pytest-cov` eine Abhängigkeit ist.

## uv-build {#uv-build}

| | |
| --- | --- |
| Stage | build |
| Tools | `uv` |

Führt `uv build` aus.

## uv-test {#uv-test}

| | |
| --- | --- |
| Stage | test |
| Tools | `uv` |
| Output | `report`: `junit`, `cobertura` |

Führt `pytest -v --junit-xml=...` über uv aus, mit Coverage, wenn `pytest-cov` eine Abhängigkeit ist. Wird mit einer
Warnung übersprungen, wenn `pytest` keine Abhängigkeit des Moduls ist.
