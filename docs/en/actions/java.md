# Java (Gradle, Maven)

Applies to modules with `MODULE_BUILD_SYSTEM == "gradle"` or `"maven"`. Wrappers are run through the selected `java`
executable (`java ... GradleWrapperMain` / `MavenWrapperMain`), not as `gradlew` / `mvnw`, so they also work with the
JDK container. Maven Central, the Gradle plugin portal and the Gradle distribution server can be replaced by
[registry mirrors](../app/operator-config.md) (CID writes the generated mirror configuration and passes it to
the build).

## Versioning

Builds get the version through `-Pversion=...` (Gradle) or `mvn versions:set -DnewVersion=...` (Maven):

- tag builds: the tag without a leading `v` (`v1.2.3` → `1.2.3`)
- branch builds: `<branch>-<short-hash>-SNAPSHOT` (`/` replaced by `-`)

`MAVEN_VERSION` overrides it in the actions that declare the variable (`gradle-build`, `gradle-test`, `gradle-publish`,
`maven-publish`).

## Artifacts found after a build

`gradle-build` and `maven-build` also store:

| What | Artifact | Where |
| --- | --- | --- |
| Executable jars (manifest `Main-Class`) | `binary` / `jar` | the known jar output directories |
| Maven Central Portal bundles (`*.bundle.zip`, `central-bundle.zip`) | `maven-bundle` / `zip` | `build/distributions` (Gradle, root project only), Maven target dirs |
| SBOMs written by build plugins (cyclonedx-gradle, cyclonedx-maven, Spring Boot) | `sbom` / `cyclonedx-json` / `spdx-json` | the plugins' known output paths in the module and every submodule |

Only known output paths are checked, the file tree is not searched.

## gradle-build

| | |
| --- | --- |
| Stage | build |
| Tools | `java` |
| Env | `WRAPPER_VERIFICATION`, `MAVEN_VERSION` |
| Output | `binary/jar`, `maven-bundle/zip`, `sbom` |

Runs the Gradle `dist` task: everything a release ships (compile, archives, SBOMs, publication bundles), without tests
or publishing. Projects can define their own `dist` task; otherwise CID registers one depending on `assemble` through
an init script. With `WRAPPER_VERIFICATION=true` the wrapper jar and distribution are checked against the official
Gradle checksums first.

## gradle-test

| | |
| --- | --- |
| Stage | test |
| Tools | `java` |
| Env | `WRAPPER_VERIFICATION`, `MAVEN_VERSION` |
| Output | `report`: `junit`, `jacoco`, `sarif` (checkstyle) |

Runs `gradle check` and collects JUnit results, the JaCoCo report and the Checkstyle SARIF report.

## gradle-publish

| | |
| --- | --- |
| Stage | publish (main and release) |
| Runs when | `gradle` and one of `MAVEN_REPO_URL`, `MAVEN_REPO_RELEASE_URL`, `MAVEN_REPO_SNAPSHOT_URL` is set |
| Input | `maven-bundle/zip`, `maven-release-bundle/zip` |

- **Releases with a bundle**: CID uploads the bundle signed by [`maven-bundle-sign`](#maven-bundle-sign) itself, so the
  published files are exactly the files covered by the release attestation and SBOM. Details:
  [Provenance: Java libraries](../supply-chain/provenance.md).
- **Maven Central**: with `MAVEN_REPO_RELEASE_URL=https://central.sonatype.com` and a Portal user token as
  `MAVEN_REPO_RELEASE_USERNAME` / `MAVEN_REPO_RELEASE_PASSWORD`, CID uploads the signed bundle as one Portal deployment
  and waits for its validation; you then publish it in the Portal UI (or set `MAVEN_CENTRAL_PUBLISHING_TYPE=AUTOMATIC`).
  Needs `MAVEN_GPG_SIGN_PRIVATEKEY` (Central requires GPG signatures). Snapshots:
  `MAVEN_REPO_SNAPSHOT_URL=https://central.sonatype.com/repository/maven-snapshots/` (snapshots enabled for the
  namespace); a Portal url without `/repository/` skips snapshots.
- **Snapshots with a bundle**: CID uploads the bundle unsigned with a unique snapshot version
  (`<version>-<timestamp>-<build number>`) and writes the version level `maven-metadata.xml`. Branch snapshots are
  published twice: as the commit version (`main-<hash>-SNAPSHOT`) and as the moving branch version (`main-SNAPSHOT`,
  a copy with the version rewritten in poms and Gradle module files), unless `MAVEN_VERSION` is set.
- **Projects without a bundle**: `gradle publish`; the project configures its repository from the
  `MAVEN_REPO_*` variables. CID applies the sigstore-java Gradle plugin to every project with `maven-publish` through
  an init script, unless the project applies `dev.sigstore.sign` itself. Snapshots don't get the signing key.

| Variable | Description |
| --- | --- |
| `MAVEN_REPO_URL` | repository for releases and snapshots |
| `MAVEN_REPO_USERNAME` / `MAVEN_REPO_PASSWORD` | basic auth (secret) |
| `MAVEN_REPO_HEADER_NAME` / `MAVEN_REPO_HEADER_VALUE` | header auth instead of basic auth, e.g. `Deploy-Token` for GitLab |
| `MAVEN_REPO_RELEASE_*`, `MAVEN_REPO_SNAPSHOT_*` | same fields per version type, take precedence over `MAVEN_REPO_*` |
| `MAVEN_GPG_SIGN_PRIVATEKEY` | ASCII-armored private key, base64 encoded (secret), releases with `gradle publish` only |
| `MAVEN_GPG_SIGN_PASSWORD` | key passphrase (secret) |
| `MAVEN_GPG_SIGN_KEYID` | key id, only needed for sub keys with `gradle publish` |
| `MAVEN_CENTRAL_PUBLISHING_TYPE` | `USER_MANAGED` (default, publish in the Portal UI) or `AUTOMATIC`, Maven Central Portal only |
| `CID_SIGSTORE_SIGN` | `false` disables keyless Sigstore signing with `gradle publish` |
| `GITHUB_ACTOR` / `GITHUB_TOKEN` | runner-provided job credentials, used for GitHub Packages (`https://maven.pkg.github.com/<owner>/<repo>`) when no username / password / header is set |
| `MAVEN_VERSION` | version override |

## maven-bundle-sign

| | |
| --- | --- |
| Stage | package (release) |
| Runs when | `gradle` or `maven` |
| Env | `MAVEN_GPG_SIGN_PRIVATEKEY`, `MAVEN_GPG_SIGN_PASSWORD`, `CID_SIGSTORE_SIGN` |
| Input | `maven-bundle/zip` |
| Output | `maven-release-bundle/zip` |

Signs the bundles stored by `gradle-build` / `maven-build`: every published file (no checksum, signature or
`maven-metadata.xml`) gets `<file>.asc` with `MAVEN_GPG_SIGN_PRIVATEKEY` / `MAVEN_GPG_SIGN_PASSWORD` and, on github.com /
gitlab.com, `<file>.sigstore.json` keyless (`CID_SIGSTORE_SIGN=false` disables it). Signatures already in the bundle
are kept, every checksum is regenerated. The signed bundle (`<name>.release.bundle.zip`) is a release asset that
`gradle-publish` uploads, or that you can upload manually, e.g. to Maven Central. It runs without a repository; without
a bundle it does nothing, bundles with a snapshot publication are not signed.

Creating a signing key:

```bash
gpg --full-generate-key                                    # RSA (sign only), 4096 bits, no expiry
gpg --armor --export-secret-keys <KEY_ID> | base64 -w0     # → MAVEN_GPG_SIGN_PRIVATEKEY
```

## maven-build

| | |
| --- | --- |
| Stage | build |
| Tools | `java`, `mvn` |
| Output | `binary/jar`, `maven-bundle/zip`, `sbom` |

Runs `package --batch-mode -Dmaven.test.skip=true` (wrapper if present).

## maven-test

| | |
| --- | --- |
| Stage | test |
| Tools | `java`, `mvn` |
| Output | `report`: `junit`, `jacoco` |

Runs `verify --batch-mode` and collects the JUnit and JaCoCo reports.

## maven-publish

| | |
| --- | --- |
| Stage | publish (main and release) |
| Runs when | `maven` and `MAVEN_REPO_URL` is set |

Deploys with Maven. Variables: `MAVEN_REPO_URL` (required), `MAVEN_REPO_USERNAME`, `MAVEN_REPO_PASSWORD`,
`MAVEN_GPG_SIGN_PRIVATEKEY`, `MAVEN_GPG_SIGN_PASSWORD`, `MAVEN_GPG_SIGN_KEYID`, `CID_SIGSTORE_SIGN`,
`GITHUB_ACTOR` / `GITHUB_TOKEN`, `MAVEN_VERSION`.

GitHub Packages: setting the repository url to `https://maven.pkg.github.com/<owner>/<repo>` is enough, the job token is
used. Generated GitHub workflows grant the publish job `packages: write` if one of its repository url variables points
to a `*.pkg.github.com` host at plan time (also `MAVEN_REPO_RELEASE_URL` / `MAVEN_REPO_SNAPSHOT_URL` for `gradle-publish`).

For GPG signing the project must configure the `maven-gpg-plugin` (>= 3.2.0) `sign` goal; CID passes the key to the
BouncyCastle signer (`-Dgpg.signer=bc`). Keyless signing uses the sigstore-maven-plugin.
