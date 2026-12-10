# Egress Filter

The builtin egress filter restricts all network traffic of a CI job, including containers it starts, to
the step's allow list. Everything else is blocked (`block`) or only reported (`audit`).

It is how CID enforces network allow lists on **GitLab**, and it is **enabled in `block` mode** in every generated GitLab
pipeline (podman runtime). On **GitHub**, CID uses [harden-runner](https://github.com/step-security/harden-runner) with
the same allow lists instead (see [Security](index.md#network-allow-lists)). Locally it is off unless you pass
`--egress-filter`.

The allow list format is described in [Egress policy](egress-policy.md), how the filter works in
[Egress filter internals](egress-internals.md).

## Configuration

| Where | Default | How to change |
| --- | --- | --- |
| Generated GitLab pipelines (podman runtime) | `block` | operator: `cid app-run --egress-filter off|audit|block` or `CID_EGRESS_FILTER` in the app-run env (`cid app-server` always renders the default); project: a `CID_EGRESS_FILTER` CI/CD variable |
| Generated GitLab pipelines (docker runtime) | not rendered | the filter can't see containers in the dind service |
| Any `plan execute` | `off` | `--egress-filter audit|block` (default `$CID_EGRESS_FILTER`) |

Modes:

- `off`: no filter.
- `audit`: everything is allowed, requests outside the policy are reported. Audit mode never breaks a pipeline: if the
  filter can't start, the step runs anyway with a warning.
- `block`: requests outside the policy are rejected. If the filter can't start, the job fails without running the step.

## Usage

The filter runs as part of the step execution:

```bash
cid plan execute --state-file .cid/state-gitlab.json --state-wf-name main --step <slug> --egress-filter block
```

The `--egress-*` flags are listed in the [CLI reference](../cli/index.md#plan).

The policy is built from:

- the declared network access of the executed steps (`access.network`, module repositories, `NetworkURL` variables,
  [registry mirrors](../app/operator-config.md)),
- the workflow's global allow list (stored in the state file),
- the CI server and registry hosts (`CI_SERVER_HOST`, `CI_REGISTRY`), which may also resolve to private addresses,
- `--egress-allow` entries and policy files.

`plan execute` re-executes itself as a child process under the filter, because a failing step exits the process and the
filter must always be cleaned up.

## Requirements

- root / `CAP_NET_ADMIN` in the job's network namespace: a **privileged** GitLab job container,
- `nft` (nftables) or, as fallback, `iptables` / `ip6tables`,
- podman runtime; nested containers must use the host network namespace (`netns=host`, the default of the
  `quay.io/podman/stable` image).

Under the filter, the commands and containers a step starts lose the capabilities that could disable or bypass it, and
setuid binaries such as `sudo` stop working. Tools that need these capabilities (root `buildah` / `podman`, sandboxed root
`nix` builds) fail, see [Hardening](egress-internals.md#hardening).

## Traffic summary (`egress.json`)

When the filter stops, `cid plan execute` writes `.dist/<step-slug>/egress.json` for every step that ran under it. It is
uploaded with the step's artifacts. Repeated requests are merged (`count`, `time` / `last_seen`):

```json
{
  "version": 1, "mode": "audit", "inspection": true, "steps": ["dotnet-build-my-app"],
  "rules": [
    {"rule": "api.nuget.org:443", "count": 12, "requests": [{"kind": "connection", "action": "allowed", "name": "api.nuget.org", "port": 443, "count": 12}]},
    {"rule": "http://ghcr.io:443|GET,HEAD:/v2/,/v2/**,/token", "count": 64, "requests": [{"kind": "http", "method": "GET", "path": "/token", "count": 1}]}
  ],
  "denied": [{"kind": "connection", "action": "audit", "name": "crl3.digicert.com", "port": 80, "reason": "not on allow list", "count": 14}],
  "unused": ["keyserver.ubuntu.com:443"]
}
```

| Field | Content |
| --- | --- |
| `rules` | allowed traffic grouped by the policy entry that allowed it (short form). Relayed connections are listed per host / port; inspected and plain HTTP requests per method / path (at most 100 per rule, the rest is counted in `other`). |
| `denied` | everything outside the policy, blocked or passed in audit mode (the same events as `--egress-report-file`) |
| `unused` | hostname entries without traffic, candidates for tightening the policy. Static IP / CIDR entries are accepted by the firewall and never observed. |
| `tamper` | firewall changes detected during the run, see [tamper detection](egress-internals.md#tamper-detection) |

Generated CI jobs run one step each. If several steps share a filter run (local `plan execute`), every file covers all
of them (`steps`).

To find the hosts a step needs, run it in `audit` mode and read `denied`.

## Known limitations

- **Server-rendered GitLab pipelines** (`cid app-server`, `--plan-env`) don't carry the workflow's global allow list,
  only the steps' own entries and the CI server / registry hosts.
- **Container image pulls**: registry CDN hosts used by podman (e.g. `cdn01.quay.io`,
  `production.cloudflare.docker.com`) are not part of the plan.
- **docker runtime** (docker-in-docker service) is not supported: containers run in the service's network namespace.
- **IPv6 hostnames**: AAAA answers are suppressed, so v6-only destinations are unreachable by name. Static IPv6 entries
  work.
- **UDP** to allowed hostnames is rejected; HTTP/3 / QUIC clients fall back to TCP.
- **Inspected endpoints** (`type: http`): WebSockets over HTTP/2 (RFC 8441) and cleartext HTTP/2 (h2c) are not
  supported; HTTP/1.1 upgrades are. Tools with a pinned trust store (e.g. a `javax.net.ssl.trustStore` set by the
  build) don't trust the inspection CA.
- **Domain fronting** (allowed SNI, different `Host` inside TLS) is only detected on `type: http` entries. With
  Encrypted Client Hello the outer SNI is checked.
- **Server-first protocols** (e.g. SSH) are detected by a heuristic (port list, 2s timeout); `type: tcp` skips it.
- **Upstream dialing** tries addresses in order (IPv4 first), no happy eyeballs.
- **Audit mode on chatty APIs** can produce many HTTP entries (de-duplicated per path).
- **Root in the job container** outside of CID (e.g. the job script before `cid plan execute`) can remove the rules;
  local commands started by CID still run as root without the dropped capabilities, see
  [trust model](egress-internals.md#trust-model).
- A `resolv.conf` symlink (systemd stub) is rewritten at its target.
