# Build-Provenance

CID erzeugt eine [SLSA-v1](https://slsa.dev/spec/v1.1/provenance)-Provenance für jedes Artefakt vom Typ `binary`, wenn
es gespeichert wird (`<artifact>.provenance.json`, Artefakttyp `attestation`, Format `provenance`).

Wie sie veröffentlicht wird, hängt von der Release-Signierung ab:

- **Sigstore** (`sigstore-sign`, Standard auf github.com / gitlab.com): Die Statements der einzelnen Binaries werden zu
  einer [Release-Attestation](#release-attestation) zusammengeführt, `release.intoto.sigstore.json`. Die Dateien der
  einzelnen Binaries werden nicht veröffentlicht.
- **GPG** (`sign-artifacts`, mit `GPG_PRIVATE_KEY`): Jede `<binary>.provenance.json` wird wie das Binary selbst
  veröffentlicht und signiert (`.asc`).

Die Datei ist ein [in-toto Statement v1](https://github.com/in-toto/attestation/blob/main/spec/v1/statement.md)
(`_type: https://in-toto.io/Statement/v1`) mit dem Predicate-Typ `https://slsa.dev/provenance/v1`. Das Subject ist das
Artefakt unter seinem gespeicherten Dateinamen und seinem SHA-256-Digest, annotiert mit dem erzeugenden `cid.module` und
`cid.step`. CID versieht alle seine Annotation-Schlüssel mit dem Präfix `cid.`: anders als die Parameter sind
Annotationen nicht durch den Build-Typ abgegrenzt.

Der Name des Subjects kann vom Namen des Release-Assets abweichen: Erzeugen mehrere Module ein Binary mit demselben
Dateinamen, stellt das Release das Modul voran (`<module>_<name>`). Das ist erst zum Release-Zeitpunkt bekannt, nachdem
die Provenance geschrieben wurde. Verifiziere per Digest, wie es in-toto- / SLSA-Verifier tun; der Name des Subjects ist nur informativ. Die Annotation `cid.module` ist in diesem Fall das verwendete
Präfix.

## Build-Typ {#build-type}

Die Statements nutzen den CID-Build-Typ `https://cidverse.github.io/cid/supply-chain/build-type-v1`. Seine Parameter,
aufgelösten Abhängigkeiten, Laufdetails und Annotationen sind unter [CID-Build-Typ v1](build-type-v1.md) beschrieben.

## Release-Attestation {#release-attestation}

`sigstore-sign` veröffentlicht ein einzelnes [Sigstore-Bundle](https://docs.sigstore.dev/about/bundle/),
`release.intoto.sigstore.json`, im gängigen Layout von `actions/attest-build-provenance` und `slsa-github-generator`:

- Ein in-toto-Statement, dessen Subjects jedes Release-Binary und jede [CID-SBOM](sbom.md) sind, benannt nach ihrem
  **Release-Asset-Namen** und annotiert mit `cid.module`, `cid.step`, `cid.type` und `cid.format`.
  [Maven-Central-Portal-Bundles](#java-libraries-maven--gradle) fügen das Zip und jede enthaltene Datei hinzu (benannt
  nach ihrem Repository-Pfad, annotiert mit `cid.bundle`).
- Das Predicate beschreibt den Pipeline-Lauf und wird vom Signier-Job erzeugt: externe Parameter ohne `step`, interne
  Parameter ohne `runner` und `pipeline.job_id` / `job_name` sowie Builder und Aufruf des Signier-Jobs. Die
  aufgelösten Abhängigkeiten jedes Statements der einzelnen Binaries werden übernommen (dedupliziert), `startedOn` ist
  der früheste Build-Job. Ebenso die Tools jedes Steps, aus dem die Release-Dateien stammen, transitiv (aus den
  [Audit-Logs](../concepts/artifacts.md#audit-log) der Steps). So listet auch ein Bibliotheks-Release ohne Binaries seine
  Toolchain, und die Attestation nennt dieselben Build-Tools wie die [CID-SBOM](sbom.md). Tools ohne fixierte URI und
  ohne Digest werden weggelassen (nicht verifizierbar).
- Das Statement wird schlüssellos als DSSE-Envelope (Payload-Typ `application/vnd.in-toto+json`) mit der
  OIDC-Identität des Jobs signiert, in Rekor festgehalten und mit Zeitstempel versehen.

Jede Release-Datei lässt sich mit diesem einen Bundle verifizieren (cosign 3.0.6+: ältere Versionen prüfen den
Predicate-Typ dieser Bundles nicht, und `--new-bundle-format` ist seit 3.0 Standard):

```bash
cosign verify-blob-attestation \
  --bundle release.intoto.sigstore.json \
  --type slsaprovenance1 \
  --certificate-identity-regexp '^https://github.com/<owner>/<repo>/' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  <file>
```

GitLab: `--certificate-identity-regexp '^https://gitlab.com/<group>/<project>//'` und
`--certificate-oidc-issuer https://gitlab.com`. Auf GitHub funktioniert auch `gh attestation verify <file> --bundle
release.intoto.sigstore.json --repo <owner>/<repo>`.

### GitHub Artifact Attestations {#github-artifact-attestations}

Auf github.com speichert `sigstore-sign` außerdem eine Provenance derselben Subjects als
[Artifact Attestation](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations) des
Repositorys (`POST /repos/{owner}/{repo}/attestations`, was `actions/attest` nach dem Signieren macht). Die API
akzeptiert nur SLSA-Provenance mit dem Build-Typ von GitHub Actions (`https://actions.github.io/buildtypes/workflow/v1`),
daher ist das eine zweite, separat signierte Kopie der Release-Attestation, umgestellt auf diesen Build-Typ. Die Felder,
die der Build-Typ definiert, werden wie bei `actions/attest-build-provenance` aus den Claims des OIDC-Tokens des Jobs
gesetzt: externe Parameter (Workflow-Ref / -Repository / -Pfad), `internalParameters.github`, die Quelle als erste
aufgelöste Abhängigkeit, Builder-ID und Invocation-ID. Alles andere bleibt erhalten: Subjects mit ihren Annotations, die
aufgelösten Abhängigkeiten (Build-Provenance, Tools), Builder-Version / -Abhängigkeiten und Zeitstempel des Laufs; die
internen CID-Parameter wandern nach `internalParameters.cid`. Nur die externen CID-Parameter (Step, Trigger) entfallen,
da der Build-Typ alle externen Parameter definiert. `release.intoto.sigstore.json` bleibt die maßgebliche
Release-Attestation. Sie erscheint
unter den *Attestations* des Repositorys, und `gh attestation verify <file> --repo <owner>/<repo>` findet sie über den
Digest der Datei ohne `--bundle`. Der Job bekommt `attestations: write` über die Ressource `attestations` der Action.
Ein fehlgeschlagener Upload lässt `sigstore-sign` und damit das Release fehlschlagen, da die Release Notes auf
`gh attestation verify` verweisen. Attestations privater / interner Repositorys brauchen GitHub Enterprise Cloud, solche
Projekte brauchen es also oder müssen die Sigstore-Signierung abschalten (`CID_SIGSTORE_SIGN=false`). GitHub Enterprise
Server hat keine Artifact Attestations, der Upload wird dort übersprungen. Das Bundle wird in
jedem Fall mit der öffentlichen Sigstore-Instanz (Public Good) signiert, nie mit der privaten von GitHub.

## Java-Bibliotheken (Maven / Gradle) {#java-libraries-maven--gradle}

`maven-publish`, `maven-bundle-sign` (Bundles) und `gradle publish` signieren Releases (git-Tags) auf github.com /
gitlab.com schlüssellos mit Sigstore (sigstore-java): Jede veröffentlichte Datei bekommt ein Bundle `<file>.sigstore.json` (eine
Message-Signatur über die Datei, keine Attestation), das daneben in das Maven-Repository hochgeladen wird.
Abschaltbar mit `CID_SIGSTORE_SIGN=false`. Snapshots, selbst betriebene Instanzen und Pull Requests werden nicht
signiert. Die GPG-Signierung (`MAVEN_GPG_SIGN_*`) ist davon unabhängig und wird von Maven Central weiterhin verlangt.

- **Gradle**: CID wendet `dev.sigstore.sign-base` (`sigstore-gradle-sign-base-plugin`, aus dem Gradle-Plugin-Portal)
  über ein Init-Skript (`--init-script`) auf jedes Projekt mit `maven-publish` an und signiert alle Publikationen, wie
  `dev.sigstore.sign`. Am Projekt ist keine Änderung nötig. Das Projekt muss `dev.sigstore:sigstore-java` auflösen
  können (z. B. `mavenCentral()`). Projekte, die die Sigstore-Plugins selbst anwenden, behalten ihre eigene
  Konfiguration.
- **Maven**: Das Projekt konfiguriert das Goal `sign` von `dev.sigstore:sigstore-maven-plugin`. Ein Plugin lässt sich
  nicht von der Kommandozeile zum `deploy`-Lifecycle hinzufügen, und ein direkter Aufruf von `deploy:deploy` würde
  Plugins der Deploy-Phase wie `central-publishing-maven-plugin` überspringen. CID stellt die OIDC-Identität bereit und
  übergibt `-Dsigstore.skip=true`, wenn nicht signiert wird.

OIDC-Identität: GitLab-Jobs bekommen `id_tokens: SIGSTORE_ID_TOKEN` (`aud: sigstore`), an sigstore-java als
`SIGSTORE_JAVA_ID_TOKEN` übergeben. Auf GitHub fordert sigstore-java selbst ein frisches Token an
(`ACTIONS_ID_TOKEN_REQUEST_*`, `id-token: write`), da Tokens kurzlebig sind und der Build vor dem Signieren läuft.

```bash
cosign verify-blob --bundle mylib-1.0.0.jar.sigstore.json \
  --certificate-identity-regexp '^https://github.com/<owner>/<repo>/' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  mylib-1.0.0.jar
```

### Ausführbare Jars und Maven-Central-Bundles {#executable-jars-and-maven-central-bundles}

`gradle-build` führt den Gradle-Task `dist` aus, siehe [gradle-build](../actions/java.md#gradle-build). Ein Projekt, das
`dist` definiert, bestimmt, was gebaut wird, z. B. `tasks.register("dist") { dependsOn("assemble", "cyclonedxBom") }`.

`gradle-build` / `maven-build` prüfen nach dem Build `build/libs` / `target` des Moduls und jedes Subprojekts:

- **Ausführbare Jars** (Manifest `Main-Class`, z. B. Spring-Boot- oder Shadow-Jars; `-sources`-, `-javadoc`-,
  `-plain`-, `-tests`- und `original-*`-Jars werden übersprungen) werden als `binary` / `jar` gespeichert. Wie Go- /
  Cargo-Binaries bekommen sie eine eigene Provenance, `.sha256` / `SHA256SUMS`, Signaturen und werden als
  Release-Assets veröffentlicht.
- **Maven-Central-Portal-Bundles** (`build/distributions/*.bundle.zip`,
  `target/central-publishing/central-bundle.zip` des `central-publishing-maven-plugin`; am Inhalt geprüft: eine pom im
  Maven-Repository-Layout) werden als `maven-bundle` / `zip` gespeichert. Das Bundle muss vom Gradle-Task `dist`
  / Maven `package` erzeugt werden. Bundles sind kein Release-Asset und nicht GPG-signiert
  (`sign-artifacts`); `sigstore-sign` fügt das Zip und jede enthaltene Datei zur Release-Attestation hinzu und
  überspringt dabei Signaturen und Checksummen im Bundle (`.asc`, `.md5`, `.sha1`, `.sha256`, `.sha512`,
  `.sigstore.json`) und Repository-Metadaten (`maven-metadata.xml`: vom Repository selbst erzeugt, sein
  Build-Zeitstempel `<lastUpdated>` würde nie übereinstimmen). Ein aus einem Maven-Repository heruntergeladenes Jar
  lässt sich dann per Digest gegen die Release-Attestation verifizieren
  (`gh attestation verify lib-1.0.0.jar --repo <owner>/<repo>`), **solange die veröffentlichte Datei Byte für Byte mit
  der gebündelten übereinstimmt**. `gradle-publish` veröffentlicht Releases daher aus dem Bundle, siehe
  [Maven-Bundles veröffentlichen](#publishing-maven-bundles). `maven-publish` und `gradle-publish`
  ohne Bundle bauen in ihrem eigenen Job erneut, was nur mit einem reproduzierbaren Build dieselben Bytes ergibt
  (Gradle: `preserveFileTimestamps = false`, `reproducibleFileOrder = true`; Maven: `project.build.outputTimestamp`).

#### Maven-Bundles veröffentlichen {#publishing-maven-bundles}

`gradle-publish` lädt die Bundles des Moduls hoch, statt `gradle publish` auszuführen, für Releases das signierte
`maven-release-bundle` von `maven-bundle-sign`, für Snapshots das `maven-bundle` des Builds:

- **Erkennung**: Versionen werden aus dem Bundle hochgeladen, wenn der Build eines gespeichert hat, sonst fällt CID auf
  `gradle publish` zurück. `gradle-build` speichert nur das Bundle des Root-Projekts: In
  Multi-Projekt-Builds enthält es die Publikationen aller Subprojekte, Bundles der Subprojekte werden ignoriert.
- **Vertrag**: Das Bundle ist die Publikation, alles darin wird hochgeladen, nichts sonst. Jede pom darin muss die zu
  veröffentlichende Version haben (veraltete Bundles scheitern).
- **Snapshots**: Die Dateien werden in eine eindeutige Snapshot-Version umbenannt (`<version>-<timestamp>-<build number>`,
  die Build-Nummer folgt der `maven-metadata.xml` auf Versionsebene im Repository, Dateien mit einfachem `-SNAPSHOT`
  oder eindeutigem Namen werden beide akzeptiert) und bekommen frische Metadaten auf Versionsebene (auch auf
  Artefaktebene, wenn das Bundle keine hat). Snapshots werden weder signiert noch als Release-Bundle gespeichert.
  Branch-Snapshots werden zusätzlich als mitlaufende Branch-Version veröffentlicht (`main-SNAPSHOT` neben
  `main-<hash>-SNAPSHOT`, sofern `MAVEN_VERSION` nicht gesetzt ist): eine Kopie des Bundles mit umgeschriebenen Pfaden
  und Versionen in poms, Gradle-Modul-Dateien und Metadaten auf Artefaktebene, hochgeladen vor der Commit-Version, damit
  `latest` in den Metadaten auf Artefaktebene die Commit-Version bleibt. Gradle-Modul-Dateien werden in beiden auf die
  umbenannten Dateinamen aktualisiert.
- **Signierung** (Releases): `maven-bundle-sign` (Stage `package`, auch ohne Repository) gibt jeder veröffentlichten
  Datei (keine Checksumme, Signatur oder `maven-metadata.xml`) `<file>.asc` (`MAVEN_GPG_SIGN_PRIVATEKEY` /
  `MAVEN_GPG_SIGN_PASSWORD`) und, für Releases auf github.com / gitlab.com,
  `<file>.sigstore.json` (ein Message-Signatur-Bundle wie das von sigstore-java, ein ephemerer Schlüssel und Fulcio-Zertifikat pro Job, ein Rekor-Eintrag pro Datei). Bereits im Bundle
  vorhandene Signaturen bleiben erhalten. Danach wird jede Checksumme (`.md5`, `.sha1`, `.sha256`, `.sha512`) neu
  erzeugt, auch für Signaturen und Metadaten.
- **Upload**: HTTP-`PUT` jeder Datei in das aufgelöste `MAVEN_REPO_*`-Repository (release- / snapshot-spezifische
  Variablen zuerst, Basic Auth oder `MAVEN_REPO_*_HEADER_NAME` / `_VALUE`). Reihenfolge: Publikationsdateien mit ihren
  Signaturen und Checksummen, dann die poms, dann zuletzt `maven-metadata.xml`, zusammengeführt mit den aktuellen
  Metadaten des Repositorys (Versionen hinzugefügt, `latest` / `release` gesetzt, `lastUpdated` jetzt) mit frischen
  Checksummen; Metadaten, die existieren, aber nicht gelesen werden können (Status außer 200 / 404 / 410), lassen das
  Deployment scheitern, statt ersetzt zu werden. Ein abgelehnter Upload von `.sha256` / `.sha512` erzeugt nur eine
  Warnung (wie bei Gradle lehnen ältere Repositorys sie ab). Erneute Läufe sind sicher: Identische Dateien werden
  übersprungen, vorhandene Signaturen bleiben, eine andere Datei unter einem vorhandenen Pfad scheitert.
- **Maven Central Portal** (Release-Repository-URL auf `central.sonatype.com`, nicht `/repository/...`): Das signierte
  Bundle ohne Repository-Metadaten wird als ein Deployment über die Publisher-API des Portals hochgeladen
  (Portal-User-Token als Benutzername / Passwort, gesendet als Bearer-Token), benannt nach der Bundle-Datei ohne ihre
  Endung (`lib-1.0.0`). Jede veröffentlichte Datei braucht eine
  `.asc`-Signatur. CID wartet, bis das Portal das Deployment validiert hat (bis zu 15 Minuten, eine fehlgeschlagene
  Validierung lässt den Job mit den Fehlern des Portals scheitern); danach wird es in der Portal-Oberfläche
  veröffentlicht (`MAVEN_CENTRAL_PUBLISHING_TYPE=USER_MANAGED`, Standard), oder das Portal veröffentlicht es sofort
  (`AUTOMATIC`). Snapshots gehen wie bei jedem anderen Repository nach
  `https://central.sonatype.com/repository/maven-snapshots/`.
- **Release-Asset**: Das signierte Bundle (`<name>.release.bundle.zip`, ein anderer
  Name als das unsignierte Bundle, das die Release-Attestation abdeckt) wird als `maven-release-bundle` / `zip`
  gespeichert, von `gradle-publish` hochgeladen und von `github-release-publish` / `gitlab-release-publish` veröffentlicht.
  Es wird weder erneut signiert noch ist es ein Attestation-Subject, die Dateien darin
  sind es.
