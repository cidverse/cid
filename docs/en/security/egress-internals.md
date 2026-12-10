# Egress Filter Internals

How the [egress filter](egress-filter.md) enforces the [policy](egress-policy.md) inside a job.

## How it works

```
inside the job network namespace (job container + nested podman containers with netns=host):

  process ──1. DNS query────────────► DNS proxy (127.0.0.1:53) ──allowed names──► upstream DNS
  process ◄─2. synthetic 198.18.x.y── DNS proxy
  process ──3. TCP 198.18.x.y:443───► nft nat redirect ──► proxy (127.0.0.1:15001) ──4. real address──► server
  process ──anything else───────────► nft filter: log + reject ──NFLOG──► report

upstream DNS queries and proxy connections use a marked socket that the firewall lets through
```

1. **DNS proxy** (`dnsproxy`): `resolv.conf` points to a local DNS server. Names that are not allowed get `NXDOMAIN`
   (block mode). Allowed names are answered with a **synthetic address** from `198.18.0.0/15` (RFC 2544, never routed)
   that is stable per name. AAAA / HTTPS / SVCB answers are empty, so clients can't bypass the mapping. Other query
   types are forwarded to the original nameservers.
2. **Firewall** (`firewall`): a dedicated nftables table `inet cid_egress` (iptables chain `CID-EGRESS` as fallback),
   hooked into `output` and `forward`:
   - TCP to the synthetic range is redirected (`nat`) to the transparent proxy,
   - loopback (by interface **and** by destination `127.0.0.0/8` / `::1`, because after the nat redirect the filter
     hook still sees the original output interface), established connections and the filter's own upstream connections
     (socket mark `0xc1d0`) pass,
   - IPv6 neighbor discovery / MLD reports to `fe80::/10` / `ff02::/16` pass without a report (kernel generated,
     required to reach the gateway),
   - static IP / CIDR policy entries pass,
   - everything else is logged via `NFLOG` and rejected (TCP reset / ICMP).

   Setup is one atomic `nft -f -` script, teardown is `delete table`. Other tables are never touched.
3. **Transparent proxy** (`proxy`): reads the original destination (`SO_ORIGINAL_DST`), maps the synthetic address
   back to the hostname, checks hostname and port against the policy, resolves the **real** address itself and
   connects on a marked socket. Because the firewall only ever allows the proxy, allowing a name never allows other
   names that share its (CDN) address. Per connection:
   - **TLS**: the ClientHello SNI must match the hostname. Plain endpoints are relayed without decryption.
   - **Plain HTTP**: the `Host` header must match the hostname.
   - **`type: http`**: TLS is terminated with the [inspection CA](egress-policy.md#inspection-ca), every request is
     checked against the entry's rules, allowed requests are forwarded by a reverse proxy.
   - **Other protocols** / `type: tcp`: relayed as-is (server-first protocols like SSH are detected by port / timeout).
4. **Address guard** (`policy.AddressGuard`): resolved addresses are checked before connecting. Loopback, link-local
   (including the cloud metadata service `169.254.169.254`), unspecified and multicast addresses are always rejected;
   private / CGNAT ranges only via `allowed-ips` or a static CIDR entry. The CI server / registry hosts may always
   resolve to private addresses (self-hosted instances). This prevents DNS rebinding / SSRF through an allowed name.
5. **Tamper detection**: see [below](#tamper-detection).
6. **Reporting** (`report`): DNS queries, connections and HTTP requests outside the policy are logged once (with
   counts), appended to the `--egress-report-file` (JSON lines) and summarized on shutdown. Direct connections that
   bypass DNS (hardcoded IPs) are reported via `NFLOG`.

### Cleanup and crash recovery

All changes (firewall rules, `resolv.conf`, trust bundles) are reverted on shutdown. SIGINT / SIGTERM are forwarded to
the step process and the filter is only removed after it exited, so the step never runs unfiltered. If the process is
killed hard (SIGKILL / OOM), the next run recovers: the nftables table / iptables chains are recreated from scratch,
`resolv.conf` is restored from its backup (`/etc/resolv.conf.cid-egress.bak`) and leftover inspection CAs are removed
from the trust bundles.

## Tamper detection

Right after setup the filter takes a snapshot of the whole ruleset (`nft -s list ruleset`, or `iptables -S` /
`ip6tables -S` of the `filter`, `nat`, `mangle` and `raw` tables) and compares it every second. Other tables are
included because rules there can bypass the egress chain (set the socket mark, accept before the jump). On any change,
or if the rules can't be read 3 times in a row:

- `block`: the step and all its descendant processes are killed, `cid plan execute` fails, and the rules are left in
  place on shutdown (all egress stays blocked until the job ends).
- `audit`: the change is reported, the step keeps running.

The change (added / removed lines) is logged and written to `egress.json` (`tamper`). This is detection, not
protection: root in the step can still act between two checks or replace the `nft` / `iptables` binaries. Processes that
detached themselves (podman's `conmon`) are not killed; in CI they end with the job container. Nested containers must
not change the firewall either: with `netns=host` (as set by `quay.io/podman/stable`) they don't, a bridge network would
add netavark rules and trigger the detection.

## Hardening

CID itself keeps its privileges (it manages the filter and starts podman). The processes it starts lose the
capabilities that allow container escapes or could disable / bypass the filter: `NET_ADMIN`, `NET_RAW`, `SYS_ADMIN`,
`SYS_MODULE`, `SYS_RAWIO`, `DAC_READ_SEARCH`, `SYS_PTRACE`, `BPF`, `PERFMON` (`hardening.DroppedCapabilities`). `NET_RAW`
matters on its own: it is enough to set `SO_MARK`, the mark the firewall lets through.

| Started process | Hardening |
| --- | --- |
| Containers (executables, container actions) | **always**, with or without the filter: `--cap-drop=<cap>` for each capability and `--security-opt=no-new-privileges` (setuid binaries like `sudo` inside the image stop working). Images that request `privileged` or one of these capabilities in the catalog are never started. |
| Local commands (host / Nix executables) | **only under the filter** (without it CID usually isn't root, and `no_new_privs` would break `sudo` on developer machines). Started through an exec shim (`cid __cid-egress-exec <mode> <path> -- <argv...>`) that removes the capabilities from the bounding, inheritable and ambient sets, sets `no_new_privs` and executes the command. In block mode the command doesn't run if that fails (exit `126`), audit mode runs it with a warning. |

Under the filter the child `cid plan execute` gets `CID_EGRESS_FILTER_ACTIVE=<mode>`.

## Trust model

CID is trusted, everything it starts is not. Processes started under the filter run without the capabilities to change
the rules or set the bypass mark; changes are detected anyway (tamper detection).

Remaining gaps:

- Root in the job container outside of CID (e.g. the job's own script before `cid plan execute`) can remove the rules.
- Local commands still run as root without these capabilities: they can kill CID (the filter then fails closed) and
  write any file, e.g. replace a binary CID runs later with full privileges.

## Packages

| Package | Responsibility |
| --- | --- |
| `egress` | `Run` / `Config`: wires everything together, ordered cleanup; `RunCommand`: runs a command under the filter (signal forwarding, cleanup after exit) |
| `policy` | modes, endpoints / allow list, YAML policy file, HTTP rule evaluation, address guard |
| `report` | events, de-duplication, JSON-lines report, summary |
| `synthetic` | synthetic address pool |
| `dnsproxy` | DNS server (synthetic answers), upstream resolution with cache, `resolv.conf` |
| `firewall` | backend selection, nftables + iptables backends, NFLOG reader, socket mark, ruleset watcher |
| `proxy` | transparent proxy: SNI / Host checks, TLS termination, HTTP/1.1 + HTTP/2 inspection, relay |
| `ca` | ephemeral inspection CA, system trust bundle install / restore, Java truststore |
| `hardening` | dropped capabilities, container arguments, exec shim for local commands |

Firewall backends take an explicit command / script runner (`firewall.ExecRunner`, `firewall.ExecNFT`) without default,
so tests can't modify the host by accident; all tests run unprivileged. The socket mark (`0xc1d0`) and the NFLOG group
(`1043`) are configurable but not checked for collisions.
