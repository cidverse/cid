# Rust

Gilt für Module mit `MODULE_BUILD_SYSTEM == "cargo"` (eine `Cargo.toml`). crates.io kann durch einen
[Registry-Mirror](../app/operator-config.md) ersetzt werden (CID übergibt die erzeugte Cargo-Konfiguration).

## cargo-build {#cargo-build}

| | |
| --- | --- |
| Stage | build |
| Tools | `cargo` |
| Output | `binary`, `crate` |

Führt `cargo build --release` und `cargo package --allow-dirty` aus und speichert das Release-Binary
(`target/release/<package>`) und das Crate (`target/package/<package>-<version>.crate`).

## cargo-test {#cargo-test}

| | |
| --- | --- |
| Stage | test |
| Tools | `cargo`, `cargo-nextest` |
| Output | `report`: `junit` |

Führt `cargo nextest run --profile=ci` mit einer erzeugten nextest-Konfiguration aus, die JUnit-Ergebnisse schreibt.
