# .NET

Gilt für Module mit `MODULE_BUILD_SYSTEM == "dotnet"`. NuGet kann durch einen
[Registry-Mirror](../app/operator-config.md) ersetzt werden.

## dotnet-build {#dotnet-build}

| | |
| --- | --- |
| Stage | build |
| Tools | `dotnet` |

Führt `dotnet restore` und `dotnet build --no-restore --configuration Release` aus.

## dotnet-test {#dotnet-test}

| | |
| --- | --- |
| Stage | test |
| Tools | `dotnet` |
| Output | `report`: `junit`, `cobertura` (und `trx`) |

Führt `dotnet restore` und `dotnet test --no-restore` aus und sammelt Ergebnisse und Coverage. Die Reporter hängen von
der Testplattform ab:

| Testplattform | TRX | Coverage (Cobertura) | JUnit |
| --- | --- | --- | --- |
| VSTest (Standard) | `--logger:"trx"` | `--collect "Code Coverage;Format=cobertura"` | wenn `JunitXml.TestLogger` referenziert ist |
| Microsoft.Testing.Platform (Opt-in über `global.json`) | wenn `Microsoft.Testing.Extensions.TrxReport` oder `MSTest.Sdk` referenziert ist | wenn `Microsoft.Testing.Extensions.CodeCoverage` oder `MSTest.Sdk` referenziert ist | wenn `JunitXml.TestLogger` referenziert ist |
