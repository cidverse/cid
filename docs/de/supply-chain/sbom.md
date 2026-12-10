# CID-SBOM

Jedes Release enthält eine SBOM pro Modul, die **CID-SBOM**:

| Datei | Format | Verwendung |
| --- | --- | --- |
| `cid-<module>.spdx3.json` | SPDX 3.0.1 | das vollständige Dokument |
| `cid-<module>.cdx.json` | CycloneDX 1.6 | Export für Tools, die SPDX 3 nicht lesen, nur Standardfelder |

Beide sind Release-Assets, signiert und Teil der [Release-Attestation](provenance.md#release-attestation). Es gibt
kein SPDX-2.x-Release-Asset.

## Warum eine zusammengeführte SBOM {#why-a-merged-sbom}

Ein Modul bekommt meist mehrere SBOMs: `syft-sbom` scannt das Modulverzeichnis, und Build-Plugins (cyclonedx-maven,
cyclonedx-gradle, Spring Boot) beschreiben, was der Build aufgelöst hat. Sie überschneiden sich, weichen im Detail aber
voneinander ab: syft sieht Dateien auf der Platte, die Build-Plugins kennen exakte Versionen, Scopes und den
Abhängigkeitsbaum. `sbom-merge` kombiniert sie zu einem Dokument und hält fest, welches Tool was gemeldet hat.

```
build plugins (CycloneDX) ─┐
syft-sbom (syft-json) ─────┼─► sbom-merge ─► cid-<module>.spdx3.json + cid-<module>.cdx.json
binaries, maven bundles ───┘   (package stage, release workflows)
```

Die Tool-SBOMs bleiben CI-Artefakte in `.dist/`; ihr Inhalt ist vollständig in der CID-SBOM enthalten, die ihren
SHA-256 als Inputs festhält. Statt der CycloneDX-Ausgabe von syft wird dessen natives Format verwendet, weil der
CycloneDX-Encoder Metadaten verwirft (z. B. den Commit, auf den eine GitHub Action fixiert ist). Wann die Steps laufen,
steht unter [SBOM-Actions](../actions/sbom.md).

## Was enthalten ist {#whats-in-it}

| Inhalt | Wie |
| --- | --- |
| Root-Paket | das Modul; bei Maven / Gradle die veröffentlichte Koordinate aus der pom des Bundles |
| Pakete | jedes Paket, das ein Input gemeldet hat, identifiziert über die normalisierte purl; alle purl-Schreibweisen bleiben erhalten |
| Dateien | Datei-Komponenten (z. B. Workflows, Jars) mit Pfaden relativ zum Modul, nie Runner-Pfade |
| Subjects | die veröffentlichten Binaries und Maven-Bundle-Dateien des Moduls, benannt wie die Subjects der [Release-Attestation](provenance.md#release-attestation), mit SHA-256; eine veröffentlichte Datei lässt sich per Digest gegen beide verifizieren |
| Lizenzen | jede Lizenz, die ein Input angibt, mit den Tools, die sie angegeben haben; das Root bekommt zusätzlich die Lizenzen der veröffentlichten pom; Pakete ohne Lizenz bekommen ein explizites „no assertion“ |
| Copyright | aus den Inputs übernommen; das Root bekommt die Copyright-Zeilen der Lizenzdatei des Moduls |
| Hashes | übernommen; GitHub Actions bekommen den Commit, auf den sie fixiert sind; das Root bekommt den SHA-256 seiner primären veröffentlichten Datei |
| Supplier | übernommen; das Root wird von `CID_SBOM_SUPPLIER` geliefert, sonst vom Projekt; GitHub Actions von ihrem Owner, Maven-Pakete von ihrer groupId. Keine Netzwerkabfragen. |
| Build-Zeit-Pakete | GitHub Actions, Wrapper-Jars, Dateien unter `.github/` und `*/wrapper/` sowie Abhängigkeiten außerhalb des Runtime-Scopes der veröffentlichten pom (Gradle `compileOnly`, Maven `provided` / `test`) |
| Build-Tools | CID selbst und jedes Container-Image (per Digest) und Host-Executable (per SHA-256), das in den Steps lief, die die Release-Inputs erzeugt haben, transitiv, aus den [Audit-Logs](../concepts/artifacts.md#audit-log) der Steps. Die Release-Attestation listet dieselben Tools. |
| Abhängigkeiten | die Vereinigung der Abhängigkeitskanten aller Inputs; Pakete, zu denen nichts führt, werden als abgeleitete Beziehung vom Root aus verknüpft |
| Evidenz | pro Input und Paket: die Technik (Manifest- oder Binäranalyse) und, nur wenn der Input eine meldet, eine Konfidenz |
| Erstellungszeit | der Commit-Zeitpunkt (`NCI_COMMIT_TIMESTAMP`), sodass die SBOM eines Commits Byte für Byte reproduzierbar ist |

Build-Tools decken nur die Jobs ab, deren Ergebnis das Release erreicht; Test-, Lint- und Scan-Jobs werden nicht
aufgeführt. Die Einträge stammen aus dem eigenen State jedes Jobs, ein Tool, das seinen Job kompromittiert hat, hätte
sie also verändern können.

## Regeln beim Zusammenführen {#merge-rules}

- **Konflikte lassen das Release scheitern**: dasselbe Paket mit unterschiedlichen Hashes für einen Algorithmus (ein
  anderes Artefakt als das vom Build aufgelöste oder eine Manipulation) oder mit unterschiedlichen Repository-URLs
  (Dependency Confusion). Ein Repository, das nur ein Input meldet, ist kein Konflikt.
- **Build-Plugins gewinnen** bei Einzelwerten (Name, Version, Typ, purl-Schreibweise) gegen Scanner.
- **Alles andere wird zusammengeführt**: Hashes, CPEs, Lizenzen, Properties und Abhängigkeitskanten werden kombiniert;
  widersprüchliche Lizenzen bleiben alle erhalten.
- Frühere CID-SBOMs (`cid-*`) werden nie erneut zusammengeführt.

## SPDX-3-Dokument {#spdx-3-document}

| Was | SPDX 3 |
| --- | --- |
| Quell-Tools | `Tool`-Elemente, plus CID selbst; `createdBy` ist der `SoftwareAgent` CID |
| Welche Tools ein Paket gemeldet haben | `creationInfo.createdUsing` des Pakets |
| Welche Tools eine Lizenz / Abhängigkeit angegeben haben | das eigene `creationInfo.createdUsing` der Beziehung |
| Input-Dokumente | `software_File` (Purpose `bom`, SHA-256) als `hasInput` eines `build_Build` (Build-Typ `https://cidverse.github.io/cid/sbom-merge/v1`) |
| Subjects | `software_File` mit SHA-256 als `hasDistributionArtifact` des Roots; ein Maven-Bundle `contains` seine Dateien |
| Build-Zeit-Pakete und Tools | `LifecycleScopedRelationship` mit Scope `build` (`usesTool`, `contains`, `dependsOn`) |
| Abgeleitete Root-Verknüpfungen | `contains` mit `completeness: noAssertion` |
| CycloneDX-Properties | `extension_CdxPropertiesExtension` |

Die Evidenz pro Tool nutzt eine Extension im Namespace `https://cidverse.github.io/cid/spdx/v1#`, eine pro Input, der
das Paket gemeldet hat (`confidence`, `detail` und `scope` nur, wenn bekannt):

```json
{
  "type": "https://cidverse.github.io/cid/spdx/v1#SourceEvidence",
  "https://cidverse.github.io/cid/spdx/v1#input": "<spdxId of the input document>",
  "https://cidverse.github.io/cid/spdx/v1#tool": ["<spdxId of the tool>"],
  "https://cidverse.github.io/cid/spdx/v1#technique": "manifest-analysis",
  "https://cidverse.github.io/cid/spdx/v1#confidence": 0.9,
  "https://cidverse.github.io/cid/spdx/v1#detail": "java-pom-cataloger",
  "https://cidverse.github.io/cid/spdx/v1#scope": "required"
}
```

Element-IDs sind stabil: `urn:cid:sbom:<project path>:<module>:<version or commit>:<kind>/<key>`.

## CycloneDX-Export {#cyclonedx-export}

Nur von CycloneDX 1.6 definierte Felder, **keine `properties`**:

| Geschrieben | Nur in SPDX 3 |
| --- | --- |
| Tools, Modul (`metadata.component`), Zeitstempel | Input-Dokumente und ihre Hashes |
| Komponenten: Typ, Gruppe, Name, Version, purl, Beschreibung, erste CPE, Supplier, Scope (`excluded` für Build-Zeit), Hashes, externe Referenzen | weitere purl-Schreibweisen, weitere CPEs, Input-Properties |
| Lizenzen: IDs / Namen oder, wenn es keine gibt, der erste Ausdruck | weitere Ausdrücke, welche Tools eine Lizenz angegeben haben |
| `evidence.identity` pro Input (`methods` nur mit gemeldeter Konfidenz) | Technik / Detail ohne Konfidenz |
| Abhängigkeiten | abgeleitete Root-Verknüpfungen, Subjects |

## Einschränkungen {#limitations}

- Erzeugte Dokumente werden in CI noch nicht gegen die SPDX-3- / CycloneDX-Schemas validiert.
- SPDX-3-SBOMs von Drittanbietern werden nicht als Input akzeptiert.
- Die CID-SBOM wird noch nicht auf Schwachstellen gescannt.
