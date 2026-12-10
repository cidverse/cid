# Writing Builtin Actions

Builtin actions are Go types in `pkg/builtin/builtinaction/<group>/<action>/` implementing `actionsdk.Action`:

```go
type Action interface {
	Metadata() ActionMetadata
	Execute() error
}
```

They talk to CID only through `actionsdk.SDKClient` (the same operations the REST API offers):
execution context, commands, files, VCS, artifacts. Tests use a testify mock of the client (`common.TestSetup(t)`).

## Checklist

1. **Metadata** (`Metadata()` must work with a `nil` SDK, the catalog is built from `GetActions(nil)`):
   - `Name` (unique; duplicate names silently overwrite), `Description`, `Category`, `Scope`,
   - `Rules`: where it applies (see [Rules](../concepts/rules.md)),
   - `Access.Environment`: every variable it reads, `Secret: true` for secrets, `NetworkURL: true` for user-configured
     URLs, `Pattern: true` for runner-provided variables,
   - `Access.Executables`: tools and version constraints,
   - `Access.Network`: hosts it contacts; package registries need a mirror tag, see [Registry mirrors](#registry-mirrors),
   - `Access.Resources` / `Access.IDTokens`: platform permissions and OIDC tokens,
   - `Input.Artifacts` / `Output.Artifacts`: only declare input types that some action produces, each input creates a
     job dependency and an artifact download.
2. **Register** it in `pkg/builtin/builtinaction/actions.go`.
3. **Add it to the workflow** in `pkg/builtin/builtinworkflow/workflow-main.go` (stage + optional workflow-type rule),
   otherwise it never runs.
4. **Read env** through the execution context (`ModuleExecutionContextV1` / `ProjectExecutionContextV1`), which only
   contains the declared variables. Don't base decisions on the unfiltered `sdk.Env`.
5. **Store outputs** with `ArtifactUploadV1` (type / format matching `Output.Artifacts`).
6. **Test** with the SDK mock; run `go test ./pkg/app/appgithub/ ./pkg/app/appgitlab/ ./pkg/builtin/builtinaction/...`
   when the change affects generated workflows.

Renaming an action changes step slugs, job names and state keys of every generated pipeline.

## Registry mirrors

- Tag the upstream registry hosts in the action's `Access.Network` with `Registry: actionsdk.Registry<X>` (shared lists
  like `common.NetworkNpm` or `gradlecommon.NetworkJvm` are already tagged).
- A tagged action must use the mirror at runtime, otherwise it loses access to the registry. Tools configured by
  environment work automatically. Tools that need files or arguments use the `MirrorArgs` helpers (or
  `common.MirrorConfigFile` for a new tool).
- Tools that can't use a mirror keep the upstream hosts with `common.WithoutRegistry(...)`.

See [Operator configuration](../app/operator-config.md#registry-mirrors) for the mirror types and how they are
applied.

## Documentation

Add the action to the [action catalog](../actions/index.md) and its ecosystem page, in both languages.
