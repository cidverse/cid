# Concepts

These pages explain the model behind CID: what it detects in a repository, how it turns that into a pipeline, and how
the steps run. Read [Pipeline model](pipeline-model.md) first; the other pages go into detail on one part of it.

- [Pipeline model](pipeline-model.md): modules, workflows, stages, actions, steps and how a plan is built
- [CI normalization (normalizeci)](normalizeci.md): one set of `NCI_*` variables for every CI system and local runs
- [Module detection (repoanalyzer)](repoanalyzer.md): how CID finds the modules of a repository
- [Rules](rules.md): CEL expressions and their variables
- [Artifacts and state](artifacts.md): `.dist/` layout, artifact types, passing outputs between jobs
- [Executables](executables.md): how CID finds and runs tools (host, container, Nix)
