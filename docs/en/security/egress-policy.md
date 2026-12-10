# Egress Policy

The [egress filter](egress-filter.md) and harden-runner enforce the same allow lists. Entries use the shape of an
action's network access (`access.network`: `host`, `type`, `httpRules`, `allowedIPs`). The plan and state file store
each entry as a [short form](#short-form) string, `--egress-allow` takes the short form, and
[policy files](#policy-file) use YAML. All of them support every field.

Generated GitHub workflows only pass the host part to harden-runner (`allowed-endpoints`); types, HTTP rules and allowed
IPs are only enforced by the CID egress filter.

## Hosts

| Entry | Meaning |
| --- | --- |
| `github.com:443` | host on a port |
| `github.com` / `github.com:*` | host on any port |
| `*.githubusercontent.com:443` | subdomains (not the domain itself) |
| `140.82.112.3:443`, `[2001:db8::1]:443` | IP address |
| `10.0.0.0/8`, `[2001:db8::/32]:443` | CIDR |

## Entry types

| Type | Behavior |
| --- | --- |
| empty (default) | connection checks: TLS SNI / HTTP `Host` must match the host, the connection is relayed without decryption |
| `tcp` | raw relay, no protocol detection |
| `http` | request inspection: TLS is terminated with the [inspection CA](#inspection-ca) and every request is checked against the [HTTP rules](#http-rules) |

`allowed-ips` lists addresses / CIDRs the host may resolve to. It is needed for hosts that resolve to private
addresses, which are blocked otherwise (see [address guard](egress-internals.md#how-it-works)).

## Short form

Used in the plan, the state file and `--egress-allow`:

```
[<type>://]<host>[|<rule>]...[|ips=<prefix>,...]
```

Plain entries are just the host.

| Entry | Meaning |
| --- | --- |
| `api.nuget.org:443` | connection checks, relayed |
| `tcp://db.example:5432` | `type: tcp` |
| `http://registry.npmjs.org:443` | `type: http` without rules (inspect, allow every request) |
| `http://api.github.com:443\|GET,HEAD:/repos/cidverse/**\|/repos/cidverse/cid/issues/**` | `type: http` with two rules |
| `http://crl3.digicert.com:80\|GET,HEAD:/*.crl` | plain HTTP, inspected without the inspection CA |
| `gitlab.internal.example:443\|ips=10.20.0.0/16` | `allowed-ips` |

A rule is `<methods>:<paths>`, `<paths>` (any method, starts with `/`) or `<methods>` (any path). Methods and paths are
comma separated, so paths must not contain `,`, `|` or whitespace. Rules imply `type: http`.

## Policy file

`cid plan execute --egress-policy-file <file>`:

```yaml
network:
  # tls sni / http host verified, relayed without decryption
  - host: proxy.golang.org:443
  - host: "*.githubusercontent.com:443"

  # read-only access to the npm registry (blocks publishing)
  - host: registry.npmjs.org:443
    type: http
    http:
      rules:
        - methods: [GET, HEAD, OPTIONS]

  # GitHub API: read one organization, write only issues of one repository
  - host: api.github.com:443
    type: http
    http:
      rules:
        - methods: [GET, HEAD]
          paths: ["/repos/cidverse/**"]
        - paths: ["/repos/cidverse/cid/issues/**"]

  # raw tcp, no protocol detection
  - host: db.example:5432
    type: tcp

  # internal host that resolves to a private address
  - host: gitlab.internal.example:443
    allowed-ips: [10.20.0.0/16]

  # static network
  - host: 10.0.0.0/8
```

| Field | Description |
| --- | --- |
| `host` | see [Hosts](#hosts) |
| `type` | empty, `tcp` or `http`, see [Entry types](#entry-types) |
| `http.rules` | allowed requests as `{methods, paths}`; empty `methods` / `paths` match everything |
| `allowed-ips` | addresses / CIDRs the host may resolve to, also opens private ranges |

## HTTP rules

For `type: http` entries:

- **Deny by default**: a request is allowed if at least one rule matches it; an entry without rules allows every
  request. Whether a denied request is blocked (`403`) or only reported follows the filter mode.
- **Methods** are HTTP methods or `*`.
- **Paths**: `*` matches within one segment, `**` (whole segment) matches one or more segments. `/repos/org/repo/**`
  covers everything below the repository, not `/repos/org/repo` itself.
- Paths are matched **decoded** (`%2F` is a `/`, e.g. npm scoped packages `/@types%2Fnode`). Requests with `.` / `..`
  segments (also encoded) or a `Host` / `:authority` that doesn't match the connection are always denied.
- **Overlapping entries**: several entries can match one connection. If any of them is `type: http`, requests are
  inspected and the other entries add no request access. An `http` entry therefore restricts the host for the whole
  job.

HTTP/1.1 (including keep-alive and WebSocket upgrades) and HTTP/2 (ALPN `h2`, multiplexed streams, gRPC trailers) are
supported, independently on the client and server side.

## Inspection CA

Only created when a `type: http` entry on a port other than 80 exists (plain HTTP is inspected without it). The CA is
ECDSA P-256, valid for 24 hours and only kept in memory; leaf certificates are issued per hostname. Upstream
certificates are verified against the system roots loaded before the CA was added. Clients that don't trust the CA fail
the handshake; they are never silently downgraded to an uninspected connection.

How tools learn to trust it:

| Where | How |
| --- | --- |
| System trust bundles | the CA is appended to `/etc/pki/ca-trust/...`, `/etc/ssl/certs/ca-certificates.crt` and `/etc/ssl/cert.pem`, restored on shutdown |
| Standalone bundle | `$CID_EGRESS_CA_BUNDLE`: the roots of the environment CID runs in (`$SSL_CERT_FILE` or the system bundle, plus every certificate in `$SSL_CERT_DIR`, so internal root CAs stay trusted) and the inspection CA; removed on shutdown |
| Local commands | `SSL_CERT_FILE` points to the standalone bundle, plus `NODE_EXTRA_CA_CERTS` / `REQUESTS_CA_BUNDLE` unless already set (node, python requests / pip and rustls based tools like uv ignore the system bundles) |
| Containers | the bundle is mounted at `/cid/certs/egress-ca-bundle.crt` with `SSL_CERT_FILE`, `NODE_EXTRA_CA_CERTS`, `REQUESTS_CA_BUNDLE`, `PIP_CERT`, `CURL_CA_BUNDLE`, `GIT_SSL_CAINFO` and `CARGO_HTTP_CAINFO` pointing to it; it goes through `CID_CERT_MOUNT_DIR` like the other certificate mounts (docker-in-docker) |
| Java | a JKS truststore with the bundle's certificates (`$CID_EGRESS_JAVA_TRUSTSTORE`, password `changeit`); local commands get `-Djavax.net.ssl.trustStore=... -Djavax.net.ssl.trustStoreType=JKS -Djavax.net.ssl.trustStorePassword=changeit` appended to `JAVA_TOOL_OPTIONS`, containers get it mounted at `/cid/certs/egress-truststore.jks` with `JAVA_TOOL_OPTIONS` set (replacing an image default) |

Every JVM, including forked Gradle / Maven daemons, picks up `JAVA_TOOL_OPTIONS` and prints
`Picked up JAVA_TOOL_OPTIONS: ...` to stderr. A `javax.net.ssl.trustStore` set by the build itself (e.g. in
`gradle.properties`) takes precedence and doesn't trust the inspection CA.
