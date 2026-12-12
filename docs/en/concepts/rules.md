# Rules

Workflows, stages, workflow actions and action metadata use rules to decide what runs. A rule is a
[CEL](https://cel.dev/) expression (`type: cel`, the default and only supported type) that must evaluate to `true`.
When a list contains several rules, **one** matching rule is enough; an empty list always matches. An expression that
fails to evaluate (e.g. a missing variable) counts as not matching.

```yaml
rules:
  - type: cel
    expression: MODULE_BUILD_SYSTEM == "gomod" && CID_WORKFLOW_TYPE == "release"
```

## Variables

### Always available

| Variable | Description |
| --- | --- |
| `CID_WORKFLOW_TYPE` | `main`, `release`, `pull-request`, `nightly` (empty for local runs) |
| `NCI_COMMIT_REF_TYPE` | `branch` or `tag` |
| `NCI_COMMIT_REF_NAME` | branch or tag name |
| `NCI_COMMIT_REF_PATH` | e.g. `branch/main`, `tag/v1.2.3` |
| `NCI_REPOSITORY_HOST_TYPE` | `github`, `gitlab`, ... |
| `NCI_REPOSITORY_HOST_SERVER` | e.g. `github.com` |
| `ENV` | map of the full (filtered) environment, including CI/CD variables; secrets are `***` at plan time |

### Project scope

| Variable | Description |
| --- | --- |
| `PROJECT_BUILD_SYSTEMS` | build systems of all modules |
| `PROJECT_MODULE_ROLES` | roles of all modules with a build system (`site`, `library`, `application`, `test`) |
| `PROJECT_BUILD_SYSTEM_ROLES` | `<build-system>:<role>` of all modules with a build system (e.g. `gomod:application`) |
| `PROJECT_SPECIFICATION_TYPES` | specification types of all modules |
| `PROJECT_CONFIG_TYPES` | config types of all modules (e.g. `renovate`, `github-workflow`) |
| `PROJECT_DEPLOYMENT_TYPES` | deployment types of all modules |
| `PROJECT_LANGUAGES` | languages of all modules |

### Module scope

`MODULE_NAME`, `MODULE_SLUG`, `MODULE_TYPE`, `MODULE_BUILD_SYSTEM`, `MODULE_BUILD_SYSTEM_SYNTAX`, `MODULE_ROLE`, `MODULE_CONFIG_TYPE`,
`MODULE_SPECIFICATION_TYPE`, `MODULE_DEPLOYMENT_SPEC`, `MODULE_DEPLOYMENT_TYPE`, `MODULE_FILES`.

These names are reserved: CI/CD variables with the same name are ignored when building the rule context.

## Functions

Besides the CEL standard library (`size`, `in`, `exists`, `startsWith`, ...), CID provides the helpers of
[go-rules](https://github.com/cidverse/go-rules), e.g.:

| Function | Example |
| --- | --- |
| `getMapValue(map, key)` | `getMapValue(ENV, "SONAR_TOKEN") != ""` (empty string when missing) |
| `hasPrefix(value, prefix)` | `hasPrefix(ENV["NCI_REPOSITORY_REMOTE"], "https://github.com/")` |
| `contains(list, value)` | `contains(PROJECT_CONFIG_TYPES, "renovate")` |

Use `getMapValue(ENV, ...)` rather than `ENV["..."]` for optional variables: indexing a missing key is an evaluation
error and the rule does not match.

## Plan time vs. runtime

Rules are evaluated when the plan is generated, i.e. when the [App](../app/index.md) renders the pipeline. The plan
fixes which steps exist. To enable an action that depends on a CI/CD variable (`SONAR_TOKEN`, `GPG_PRIVATE_KEY`,
`HELM_OCI_REPOSITORY`, ...), set the variable and re-render. Secret variables are visible to rules only as `***`
(present / not present), never with their value.

## Environments

When an action's rules don't match with the project variables, they are evaluated again for every deployment
environment of the repository, using the environment's variables. Each matching environment creates its own step,
bound to that environment (GitHub `environment:`, GitLab `environment: name:`). The generator only passes the
environments whose name matches the workflow's environment pattern (e.g. `release-.*` for the release workflow).

The project variables already include the variables of the workflow environment (`main`, `release`, `nightly`) and, for `deploy`
steps of deployment modules, of the module's environment. Those steps run in that environment, see
[Protected environments](../security/environments.md).
