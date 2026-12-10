# .NET

Applies to modules with `MODULE_BUILD_SYSTEM == "dotnet"`. NuGet can be replaced by a
[registry mirror](../app/operator-config.md).

## dotnet-build

| | |
| --- | --- |
| Stage | build |
| Tools | `dotnet` |

Runs `dotnet restore` and `dotnet build --no-restore --configuration Release`.

## dotnet-test

| | |
| --- | --- |
| Stage | test |
| Tools | `dotnet` |
| Output | `report`: `junit`, `cobertura` (and `trx`) |

Runs `dotnet restore` and `dotnet test --no-restore` with result and coverage collection. Reporters depend on the test
platform:

| Test platform | TRX | Coverage (Cobertura) | JUnit |
| --- | --- | --- | --- |
| VSTest (default) | `--logger:"trx"` | `--collect "Code Coverage;Format=cobertura"` | if `JunitXml.TestLogger` is referenced |
| Microsoft.Testing.Platform (opt-in via `global.json`) | if `Microsoft.Testing.Extensions.TrxReport` or `MSTest.Sdk` is referenced | if `Microsoft.Testing.Extensions.CodeCoverage` or `MSTest.Sdk` is referenced | if `JunitXml.TestLogger` is referenced |
