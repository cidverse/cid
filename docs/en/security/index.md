# Security

CID treats each step as a least-privilege unit: it declares what it needs (environment, tools, network, platform
permissions), and the generated CI job gets exactly that.

## Least privilege per step

| Control | Mechanism |
| --- | --- |
| Environment | an action sees only `NCI_*` and the variables it declares (`access.env`); container actions get the same filtered set |
| Secrets | CI/CD variables, encrypted values in the repository, see [Secret management](secret-management.md) |
| Secrets in logs | known secret values are replaced in logs and reports, see [Log redaction](redaction.md) |
| Secrets at plan time | rules see secret CI variables only as `***`, their values never enter the plan |
| Token scopes | GitHub `GITHUB_TOKEN` scopes per job from `access.resources`; no write scopes on pull requests ([GitHub](../app/github.md#job-permissions)) |
| OIDC tokens | only jobs that declare `access.idTokens` get one (GitLab `id_tokens`, GitHub `id-token: write`) |
| Signing keys | GPG and Sigstore signing are exclusive plan-time branches, a key never reaches the other job |
| Isolated renders | the generator ignores its own process env and `.env` when rendering a project |

## Network allow lists

Every step has a network allow list, fixed when the pipeline is rendered:

- the hosts in the action's `access.network`,
- hosts of module repositories (e.g. Maven repositories from the build file),
- the host of `NetworkURL` variables' plan-time values (non-secret variables only; values with `${...}` references are
  dropped with a warning),
- the platform's global allow list (GitHub / GitLab, ghcr.io, keyserver, ...),
- with [registry mirrors](../app/operator-config.md), upstream registries are replaced by the mirror.

Entries are `host:port`, `*.domain:port`, `ip:port` or CIDR. An entry can restrict HTTP requests (`type: http` with
method / path rules, e.g. ghcr.io read-only), allow raw TCP (`type: tcp`) or allow private addresses (`allowedIPs`).
The format is described in [Egress policy](egress-policy.md).

Enforcement:

| Platform | Enforcement |
| --- | --- |
| GitHub | [harden-runner](https://github.com/step-security/harden-runner) `egress-policy: block` with `allowed-endpoints` (host part only) |
| GitLab | the builtin [egress filter](egress-filter.md), `block` by default (`CID_EGRESS_FILTER` changes the mode) |
| Local | `cid plan execute --egress-filter audit|block` |

The allow list being fixed at render time is deliberate: a project can't widen it at runtime, and changes show up in
the reviewed MR.

## Supply chain

Pinned and verified tooling, provenance, SBOMs and signing: see [Supply chain security](../supply-chain/index.md).

## Scanning

Secret scanning of the git history, SAST and dependency / misconfiguration scanning run in every pipeline, see
[Security and quality scanning](../actions/scanning.md).
