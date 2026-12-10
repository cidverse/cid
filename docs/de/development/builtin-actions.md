# Eingebaute Actions schreiben

Eingebaute Actions sind Go-Typen in `pkg/builtin/builtinaction/<group>/<action>/`, die `actionsdk.Action`
implementieren:

```go
type Action interface {
	Metadata() ActionMetadata
	Execute() error
}
```

Sie sprechen mit CID nur über `actionsdk.SDKClient` (dieselben Operationen, die die REST-API anbietet):
Ausführungskontext, Befehle, Dateien, VCS, Artefakte. Tests nutzen einen testify-Mock des Clients
(`common.TestSetup(t)`).

## Checkliste {#checklist}

1. **Metadaten** (`Metadata()` muss mit einem `nil`-SDK funktionieren, der Katalog wird aus `GetActions(nil)` gebaut):
   - `Name` (eindeutig; doppelte Namen überschreiben sich stillschweigend), `Description`, `Category`, `Scope`,
   - `Rules`: wo sie greift (siehe [Regeln](../concepts/rules.md)),
   - `Access.Environment`: jede Variable, die sie liest, `Secret: true` für Secrets, `NetworkURL: true` für vom
     Benutzer konfigurierte URLs, `Pattern: true` für vom Runner bereitgestellte Variablen,
   - `Access.Executables`: Tools und Versions-Constraints,
   - `Access.Network`: Hosts, die sie kontaktiert; Paket-Registries brauchen ein Mirror-Tag, siehe
     [Registry-Mirrors](#registry-mirrors),
   - `Access.Resources` / `Access.IDTokens`: Plattform-Berechtigungen und OIDC-Tokens,
   - `Input.Artifacts` / `Output.Artifacts`: nur Input-Typen deklarieren, die eine Action erzeugt, jeder Input erzeugt
     eine Job-Abhängigkeit und einen Artefakt-Download.
2. **Registrieren** in `pkg/builtin/builtinaction/actions.go`.
3. **Zum Workflow hinzufügen** in `pkg/builtin/builtinworkflow/workflow-main.go` (Stage + optionale Regel für den
   Workflow-Typ), sonst läuft sie nie.
4. **Umgebung lesen** über den Ausführungskontext (`ModuleExecutionContextV1` / `ProjectExecutionContextV1`), der nur
   die deklarierten Variablen enthält. Entscheidungen nicht auf das ungefilterte `sdk.Env` stützen.
5. **Ergebnisse speichern** mit `ArtifactUploadV1` (Typ / Format passend zu `Output.Artifacts`).
6. **Testen** mit dem SDK-Mock; `go test ./pkg/app/appgithub/ ./pkg/app/appgitlab/ ./pkg/builtin/builtinaction/...`
   ausführen, wenn die Änderung erzeugte Workflows betrifft.

Das Umbenennen einer Action ändert Step-Slugs, Job-Namen und State-Keys jeder erzeugten Pipeline.

## Registry-Mirrors {#registry-mirrors}

- Die Upstream-Registry-Hosts in `Access.Network` der Action mit `Registry: actionsdk.Registry<X>` taggen (gemeinsame
  Listen wie `common.NetworkNpm` oder `gradlecommon.NetworkJvm` sind bereits getaggt).
- Eine getaggte Action muss zur Laufzeit den Mirror nutzen, sonst verliert sie den Zugriff auf die Registry. Über die
  Umgebung konfigurierte Tools funktionieren automatisch. Tools, die Dateien oder Argumente brauchen, nutzen die
  `MirrorArgs`-Helfer (oder `common.MirrorConfigFile` für ein neues Tool).
- Tools, die keinen Mirror nutzen können, behalten die Upstream-Hosts mit `common.WithoutRegistry(...)`.

Die Mirror-Typen und wie sie angewendet werden, stehen unter
[App-Konfiguration](../app/operator-config.md#registry-mirrors).

## Dokumentation {#documentation}

Die Action in den [Action-Katalog](../actions/index.md) und auf der Seite ihres Ökosystems eintragen, in beiden
Sprachen.
