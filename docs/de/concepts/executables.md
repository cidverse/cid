# Executables

Actions rufen Tools nicht direkt auf. Sie fordern ein Executable über Name und Versions-Constraint an
(`access.executables`, z. B. `go`, `helm`, `trivy`), und CID wählt einen **Kandidaten**, der sie erfüllt.

## Kandidatentypen {#candidate-types}

| Typ | Quelle |
| --- | --- |
| `exec` | Binaries auf dem Host: die `localtools`-Regeln der Konfiguration (Suche im `PATH`) sowie `cid executables update` |
| `container` | Container-Images, ausgeführt mit `docker` / `podman` (Projektverzeichnis eingehängt, Caches und Zertifikate als Volumes) |
| `nix-store` | Binaries im Nix-Store des aktuellen Systems |
| `nix-shell` | Pakete aus nixpkgs, ausgeführt über `nix-shell` |

Welche Typen verwendet werden dürfen, steuert `command-execution-types` in der
[Konfiguration](../configuration/project-config.md) (Standard: `exec`, `container`, `nix-store`). `cid x --types ...`
überschreibt das für einen Befehl.

## Woher Kandidaten kommen {#where-candidates-come-from}

1. **Eingebauter Katalog**: in CID eingebettet, listet Container-Images (meist `ghcr.io/cidverse/<tool>`) mit Version
   und **Digest**, sodass Ausführungen fixiert sind.
2. **Remote-Kataloge**: mit `cid catalog add` hinzugefügte Registries (siehe [CLI](../cli/index.md#catalog)),
   zwischengespeichert in `$XDG_CONFIG_HOME/cid/repo.d/`.
3. **Discovery-Cache**: `cid executables update` durchsucht den Host (Nix-Store, nix-shell, `PATH`, Container-Pakete)
   und schreibt `$XDG_STATE_HOME/cid/executable-lock.json`. `cid executables clear` entfernt ihn.
4. **Projekt- / Standardkonfiguration**: `localtools`-Pfadregeln (z. B. `docker`, `podman`).

`cid executables list` zeigt alle Kandidaten.

## Auswahl {#selection}

Für jedes angeforderte Executable filtert CID die Kandidaten nach Name, erlaubtem Typ und Versions-Constraint und
bevorzugt die höchste Version. Zur Planzeit werden nicht auflösbare Constraints nur protokolliert: Der Step kann
trotzdem laufen, wenn auf dem Runner ein passendes Tool verfügbar ist. `cid plan generate --pin` schreibt die exakt
gewählten Versionen in den Plan (`= <version>`).

## Container-Ausführung {#container-execution}

Container-Kandidaten laufen mit:

- dem Projektverzeichnis als eingehängtem Arbeitsverzeichnis,
- den vom Paket deklarierten Tool-Caches (z. B. Poetry-Virtualenvs) als Volumes,
- CA-Zertifikaten (`CID_CERT_MOUNT_DIR` kopiert sie für Docker-in-Docker-Setups) und, unter dem Egress-Filter, der
  Inspection-CA,
- der Mirror-Umgebung des Steps (`GOPROXY`, `NPM_CONFIG_REGISTRY`, ...), wenn [Mirrors](../app/operator-config.md)
  konfiguriert sind.

Image-Digest und -Referenz werden in das Audit-Log des Steps geschrieben, das die Build-Tools der SBOM und die
Release-Attestation speist.

## JVM-Build-Wrapper {#jvm-build-wrappers}

Gradle- und Maven-Wrapper werden nicht als `gradlew` / `mvnw` ausgeführt. CID startet sie mit dem gewählten
`java`-Executable (`java ... GradleWrapperMain` / `MavenWrapperMain`), damit sie mit dem JDK-Container-Kandidaten
funktionieren.
