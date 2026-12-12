# Java (Gradle, Maven)

Gilt für Module mit `MODULE_BUILD_SYSTEM == "gradle"` oder `"maven"`. Wrapper werden über das gewählte
`java`-Executable ausgeführt (`java ... GradleWrapperMain` / `MavenWrapperMain`), nicht als `gradlew` / `mvnw`, damit
sie auch mit dem JDK-Container funktionieren. Maven Central, das Gradle-Plugin-Portal und der Gradle-Distributionsserver
können durch [Registry-Mirrors](../app/operator-config.md) ersetzt werden (CID schreibt die erzeugte
Mirror-Konfiguration und übergibt sie dem Build).

## Versionierung {#versioning}

Builds bekommen die Version über `-Pversion=...` (Gradle) oder `mvn versions:set -DnewVersion=...` (Maven):

- Tag-Builds: der Tag ohne führendes `v` (`v1.2.3` → `1.2.3`)
- Branch-Builds: `<branch>-<short-hash>-SNAPSHOT` (`/` durch `-` ersetzt)

`MAVEN_VERSION` überschreibt sie in den Actions, die die Variable deklarieren (`gradle-build`, `gradle-test`,
`gradle-publish`, `maven-publish`).

## Nach einem Build gefundene Artefakte {#artifacts-found-after-a-build}

`gradle-build` und `maven-build` speichern außerdem:

| Was | Artefakt | Wo |
| --- | --- | --- |
| Ausführbare Jars (Manifest `Main-Class`) | `binary` / `jar` | die bekannten Jar-Ausgabeverzeichnisse |
| Maven-Central-Portal-Bundles (`*.bundle.zip`, `central-bundle.zip`) | `maven-bundle` / `zip` | `build/distributions` (Gradle, nur Root-Projekt), Maven-Target-Verzeichnisse |
| Von Build-Plugins geschriebene SBOMs (cyclonedx-gradle, cyclonedx-maven, Spring Boot) | `sbom` / `cyclonedx-json` / `spdx-json` | die bekannten Ausgabepfade der Plugins im Modul und in jedem Submodul |

Es werden nur bekannte Ausgabepfade geprüft, der Dateibaum wird nicht durchsucht.

## gradle-build {#gradle-build}

| | |
| --- | --- |
| Stage | build |
| Tools | `java` |
| Env | `WRAPPER_VERIFICATION`, `MAVEN_VERSION` |
| Output | `binary/jar`, `maven-bundle/zip`, `sbom` |

Führt den Gradle-Task `dist` aus: alles, was ein Release ausliefert (Kompilierung, Archive, SBOMs,
Veröffentlichungs-Bundles), ohne Tests oder Veröffentlichung. Projekte können einen eigenen `dist`-Task definieren;
sonst registriert CID über ein Init-Skript einen, der von `assemble` abhängt. Mit `WRAPPER_VERIFICATION=true` werden
Wrapper-Jar und Distribution vorher gegen die offiziellen Gradle-Checksummen geprüft.

## gradle-test {#gradle-test}

| | |
| --- | --- |
| Stage | test |
| Tools | `java` |
| Env | `WRAPPER_VERIFICATION`, `MAVEN_VERSION` |
| Output | `report`: `junit`, `jacoco`, `sarif` (checkstyle) |

Führt `gradle check` aus und sammelt JUnit-Ergebnisse, den JaCoCo-Report und den Checkstyle-SARIF-Report.

## gradle-publish {#gradle-publish}

| | |
| --- | --- |
| Stage | publish (main und release) |
| Läuft, wenn | `gradle` und eine von `MAVEN_REPO_URL`, `MAVEN_REPO_RELEASE_URL`, `MAVEN_REPO_SNAPSHOT_URL` gesetzt ist |
| Input | `maven-bundle/zip` |
| Output | `maven-release-bundle/zip` |

- **Releases mit Bundle**: CID signiert das von `gradle-build` gespeicherte Bundle und lädt es selbst hoch, sodass die
  veröffentlichten Dateien genau die Dateien sind, die Release-Attestation und SBOM abdecken. Das signierte Bundle wird
  ein Release-Asset. Details: [Provenance: Java-Bibliotheken](../supply-chain/provenance.md).
- **Snapshots und Projekte ohne Bundle**: `gradle publish`; das Projekt konfiguriert sein Repository aus den
  `MAVEN_REPO_*`-Variablen. CID wendet das Gradle-Plugin sigstore-java über ein Init-Skript auf jedes Projekt mit
  `maven-publish` an, sofern das Projekt `dev.sigstore.sign` nicht selbst anwendet.

| Variable | Beschreibung |
| --- | --- |
| `MAVEN_REPO_URL` | Repository für Releases und Snapshots |
| `MAVEN_REPO_USERNAME` / `MAVEN_REPO_PASSWORD` | Basic Auth (Secret) |
| `MAVEN_REPO_HEADER_NAME` / `MAVEN_REPO_HEADER_VALUE` | Header-Auth statt Basic Auth, z. B. `Deploy-Token` für GitLab |
| `MAVEN_REPO_RELEASE_*`, `MAVEN_REPO_SNAPSHOT_*` | dieselben Felder pro Versionstyp, haben Vorrang vor `MAVEN_REPO_*` |
| `MAVEN_GPG_SIGN_PRIVATEKEY` | ASCII-armored Private Key, base64-kodiert (Secret) |
| `MAVEN_GPG_SIGN_PASSWORD` | Passphrase des Schlüssels (Secret) |
| `MAVEN_GPG_SIGN_KEYID` | Key-ID, nur für Unterschlüssel mit `gradle publish` nötig |
| `CID_SIGSTORE_SIGN` | `false` schaltet die schlüssellose Sigstore-Signierung ab |
| `GITHUB_ACTOR` / `GITHUB_TOKEN` | vom Runner bereitgestellte Job-Zugangsdaten, genutzt für GitHub Packages (`https://maven.pkg.github.com/<owner>/<repo>`), wenn weder Benutzer / Passwort noch Header gesetzt sind |
| `MAVEN_VERSION` | Überschreibung der Version |

Einen Signierschlüssel erstellen:

```bash
gpg --full-generate-key                                    # RSA (sign only), 4096 bits, no expiry
gpg --armor --export-secret-keys <KEY_ID> | base64 -w0     # → MAVEN_GPG_SIGN_PRIVATEKEY
```

## maven-build {#maven-build}

| | |
| --- | --- |
| Stage | build |
| Tools | `java`, `mvn` |
| Output | `binary/jar`, `maven-bundle/zip`, `sbom` |

Führt `package --batch-mode -Dmaven.test.skip=true` aus (Wrapper, falls vorhanden).

## maven-test {#maven-test}

| | |
| --- | --- |
| Stage | test |
| Tools | `java`, `mvn` |
| Output | `report`: `junit`, `jacoco` |

Führt `verify --batch-mode` aus und sammelt die JUnit- und JaCoCo-Reports.

## maven-publish {#maven-publish}

| | |
| --- | --- |
| Stage | publish (main und release) |
| Läuft, wenn | `maven` und `MAVEN_REPO_URL` gesetzt ist |

Deployt mit Maven. Variablen: `MAVEN_REPO_URL` (erforderlich), `MAVEN_REPO_USERNAME`, `MAVEN_REPO_PASSWORD`,
`MAVEN_GPG_SIGN_PRIVATEKEY`, `MAVEN_GPG_SIGN_PASSWORD`, `MAVEN_GPG_SIGN_KEYID`, `CID_SIGSTORE_SIGN`,
`GITHUB_ACTOR` / `GITHUB_TOKEN`, `MAVEN_VERSION`.

GitHub Packages: Es genügt, die Repository-URL auf `https://maven.pkg.github.com/<owner>/<repo>` zu setzen, das Job-Token
wird verwendet. Generierte GitHub-Workflows geben dem Publish-Job `packages: write`, wenn eine seiner Repository-URL-Variablen
zur Plan-Zeit auf einen `*.pkg.github.com`-Host zeigt (bei `gradle-publish` auch `MAVEN_REPO_RELEASE_URL` / `MAVEN_REPO_SNAPSHOT_URL`).

Für die GPG-Signierung muss das Projekt das Goal `sign` des `maven-gpg-plugin` (>= 3.2.0) konfigurieren; CID übergibt
den Schlüssel an den BouncyCastle-Signer (`-Dgpg.signer=bc`). Die schlüssellose Signierung nutzt das
sigstore-maven-plugin.
