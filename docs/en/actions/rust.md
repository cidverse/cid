# Rust

Applies to modules with `MODULE_BUILD_SYSTEM == "cargo"` (a `Cargo.toml`). crates.io can be replaced by a
[registry mirror](../app/operator-config.md) (CID passes the generated cargo configuration).

## cargo-build

| | |
| --- | --- |
| Stage | build |
| Tools | `cargo` |
| Output | `binary`, `crate` |

Runs `cargo build --release` and `cargo package --allow-dirty`, and stores the release binary
(`target/release/<package>`) and the crate (`target/package/<package>-<version>.crate`).

## cargo-test

| | |
| --- | --- |
| Stage | test |
| Tools | `cargo`, `cargo-nextest` |
| Output | `report`: `junit` |

Runs `cargo nextest run --profile=ci` with a generated nextest configuration that writes JUnit results.
