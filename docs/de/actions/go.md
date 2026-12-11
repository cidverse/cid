# Go

Gilt für Module mit `MODULE_BUILD_SYSTEM == "gomod"` (eine `go.mod`-Datei). Modul-Downloads laufen über den Go-Proxy /
die Checksum-Datenbank, die ein [Registry-Mirror](../app/operator-config.md) ersetzen kann.

## go-build {#go-build}

Baut das Modul und speichert die Binaries für die spätere Veröffentlichung.

| | |
| --- | --- |
| Stage | build |
| Tools | `go` |
| Output | `binary` (+ `attestation/provenance` pro Binary) |

- Führt `go mod download` aus, dann für jede Zielplattform
  `go build -buildvcs=false -ldflags "-s -w -X main.version=... -X main.commit=... -X main.date=... -X main.status=..."`
  mit `CGO_ENABLED=0`.
- Die Linker-Flags setzen `main.version` (`NCI_COMMIT_REF_RELEASE`), `main.commit`, `main.date` (RFC 3339) und
  `main.status` (Repository-Status), sodass ein `main`-Paket Build-Informationen ausgeben kann.
- **Zielplattformen** werden aus Kommentarzeilen `//go:platform <goos>/<goarch>` in `go.mod` gelesen, z. B.:

  ```
  //go:platform linux/amd64
  //go:platform linux/arm64
  //go:platform darwin/arm64
  ```

  Ohne solche Zeilen wird die Host-Plattform gebaut. Binaries heißen `<goos>_<goarch>`.

## go-test {#go-test}

| | |
| --- | --- |
| Stage | test |
| Tools | `go`, `go-junit-report`, `gocover-cobertura` |
| Output | `report`: `go-coverage`, `junit`, `cobertura` |

Führt `go test -json -parallel=4 -timeout 10m ./...` mit Coverage aus und wandelt die Ergebnisse in JUnit und Cobertura
um.

## golangci-lint {#golangci-lint}

| | |
| --- | --- |
| Stage | lint |
| Tools | `golangci-lint` |
| Output | `report`: `sarif` (zu GitHub Code Scanning hochgeladen / für GitLab umgewandelt) |

Führt golangci-lint mit der Konfiguration des Projekts aus.

## upx-optimize {#upx-optimize}

Komprimiert die Go-Binaries des Moduls mit [UPX](https://upx.github.io/). Läuft für `gomod`-Module der Rolle `application`.

| | |
| --- | --- |
| Stage | noch nicht Teil des `main`-Workflows |
| Tools | `upx` (>= 4.2.4) |
| Input | `binary` / `go` |
| Output | `binary` / `go` (+ `attestation/provenance` pro Binary) |

- Führt `upx --best --lzma` für jedes `go-build`-Binary des Moduls aus und speichert das Ergebnis unter derselben
  Artefakt-ID, sodass das komprimierte Binary das Original ersetzt.
- Nur `linux_{386,amd64,arm,arm64,mips,mipsle,ppc64le}`- und `windows_{386,amd64}`-Binaries werden komprimiert; andere
  Ziele (z. B. darwin, wo das Packen die Code-Signatur zerstört) werden übersprungen.
