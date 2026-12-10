# Python (Poetry, uv)

Applies to `pyproject.toml` modules: `MODULE_BUILD_SYSTEM == "pyproject-poetry"` or `"pyproject-uv"`. PyPI can be
replaced by a [registry mirror](../app/operator-config.md) for uv; Poetry can't use the mirror and keeps
direct access.

## poetry-build

| | |
| --- | --- |
| Stage | build |
| Tools | `poetry` |

Runs `poetry install` and `poetry build`.

## poetry-test

| | |
| --- | --- |
| Stage | test |
| Tools | `poetry` |
| Output | `report`: `junit`, `cobertura` |

Runs `poetry install` and `poetry run pytest -v --junit-xml=...`, with coverage (`--cov --cov-report xml:...`) when
`pytest-cov` is a dependency.

## uv-build

| | |
| --- | --- |
| Stage | build |
| Tools | `uv` |

Runs `uv build`.

## uv-test

| | |
| --- | --- |
| Stage | test |
| Tools | `uv` |
| Output | `report`: `junit`, `cobertura` |

Runs `pytest -v --junit-xml=...` through uv, with coverage when `pytest-cov` is a dependency. Skipped with a warning
when `pytest` is not a dependency of the module.
