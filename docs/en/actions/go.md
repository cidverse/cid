# Go

Applies to modules with `MODULE_BUILD_SYSTEM == "gomod"` (a `go.mod` file). Module downloads go through the Go proxy /
checksum database, which a [registry mirror](../app/operator-config.md) can replace.

## go-build

Builds the module and stores the binaries for later publication.

| | |
| --- | --- |
| Stage | build |
| Tools | `go` |
| Output | `binary` (+ `attestation/provenance` per binary) |

- Runs `go mod download`, then for every target platform
  `go build -buildvcs=false -ldflags "-s -w -X main.version=... -X main.commit=... -X main.date=... -X main.status=..."`
  with `CGO_ENABLED=0`.
- The linker flags set `main.version` (`NCI_COMMIT_REF_RELEASE`), `main.commit`, `main.date` (RFC 3339) and
  `main.status` (repository status), so a `main` package can print build information.
- **Target platforms** are read from `//go:platform <goos>/<goarch>` comment lines in `go.mod`, e.g.:

  ```
  //go:platform linux/amd64
  //go:platform linux/arm64
  //go:platform darwin/arm64
  ```

  Without such lines the host platform is built. Binaries are named `<goos>_<goarch>`.

## go-test

| | |
| --- | --- |
| Stage | test |
| Tools | `go`, `go-junit-report`, `gocover-cobertura` |
| Output | `report`: `go-coverage`, `junit`, `cobertura` |

Runs `go test -json -parallel=4 -timeout 10m ./...` with coverage and converts the results to JUnit and Cobertura.

## golangci-lint

| | |
| --- | --- |
| Stage | lint |
| Tools | `golangci-lint` |
| Output | `report`: `sarif` (uploaded to GitHub code scanning / converted for GitLab) |

Runs golangci-lint with the project's configuration.

## upx-optimize

Compresses the module's Go binaries with [UPX](https://upx.github.io/). Runs for `gomod` modules of role `application`.

| | |
| --- | --- |
| Stage | not part of the `main` workflow yet |
| Tools | `upx` (>= 4.2.4) |
| Input | `binary` / `go` |
| Output | `binary` / `go` (+ `attestation/provenance` per binary) |

- Runs `upx --best --lzma` on every `go-build` binary of the module and stores the result under the same artifact id,
  so the compressed binary replaces the original.
- Only `linux_{386,amd64,arm,arm64,mips,mipsle,ppc64le}` and `windows_{386,amd64}` binaries are compressed; other
  targets (e.g. darwin, where packing breaks code signing) are skipped.
