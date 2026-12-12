# Overview

CID generates and runs CI/CD pipelines. It detects the modules of a repository (Go, Java, .NET, Python, Node, Rust, Helm,
Ansible, ...) and plans a pipeline for them: build, test, lint, scan, SBOMs, signing, release and deployment. The CID
GitHub / GitLab App renders that pipeline as GitHub Actions / GitLab CI configuration and keeps it up to date through
merge requests, so projects don't maintain pipeline files. Every generated job runs the `cid` CLI, which also runs the
same steps on a developer machine.

## Capabilities

| Area | What CID does | Docs |
| --- | --- | --- |
| Pipeline planning | Detects modules, selects actions by CEL rules, wires steps by artifact type into a DAG | [Pipeline model](concepts/pipeline-model.md), [Rules](concepts/rules.md) |
| Local / CI runtime | Runs one step, a stage or the whole plan with the same command locally and in CI | [CLI reference](cli/index.md), [Running CID locally](cli/local.md) |
| Builtin actions | Build, test, lint, scan, SBOM, sign, publish and deploy actions for common ecosystems | [Action catalog](actions/index.md) |
| Default workflow | One `main` workflow, specialized per workflow type (main, release, pull request, nightly) | [Main workflow](workflows/main.md) |
| Tool execution | Uses local binaries, containers or Nix, picked by version constraints | [Executables](concepts/executables.md) |
| Artifacts and state | Stores outputs in `.dist/<step>/` with a state file, passes them between CI jobs | [Artifacts](concepts/artifacts.md) |
| Supply chain | Checksums, GPG and keyless Sigstore signing, SLSA provenance, merged SBOMs | [Supply chain](supply-chain/index.md) |
| Workflow generator | Renders GitHub Actions / GitLab CI pipelines for many repositories and keeps them up to date through merge requests | [App](app/index.md) |
| Server mode | Serves GitLab pipelines on demand through `include:remote`, no committed CI files | [GitLab server mode](app/server-gitlab.md) |
| Network hardening | Per-step network allow lists (harden-runner, builtin egress filter), least-privilege tokens | [Security](security/index.md) |
| Registry mirrors | Replaces upstream package registries with operator mirrors, in allow lists and tool configs | [Operator config](app/operator-config.md) |

## Where to start

| You want to | Read |
| --- | --- |
| use CID in your repositories (managed App on github.com / gitlab.com, configuration, releases, deployments) | [Getting started](getting-started/index.md) |
| try CID on a repository from your machine, debug a step | [Running CID locally](cli/local.md) |
| run your own App or server instance | [Self-hosted App](app/index.md), [Operator configuration](app/operator-config.md) |
| understand how a pipeline is built | [Pipeline model](concepts/pipeline-model.md), [Main workflow](workflows/main.md) |
| look up a command, action, variable or file format | [CLI](cli/index.md), [Action catalog](actions/index.md), [Configuration](configuration/index.md) |
| change CID itself | [Development](development/index.md) |
