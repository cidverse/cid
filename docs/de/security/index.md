# Sicherheit

CID behandelt jeden Step als Einheit mit minimalen Rechten: Er deklariert, was er braucht (Umgebung, Tools, Netzwerk,
Plattform-Berechtigungen), und der erzeugte CI-Job bekommt genau das.

## Minimale Rechte pro Step {#least-privilege-per-step}

| Kontrolle | Mechanismus |
| --- | --- |
| Umgebung | eine Action sieht nur `NCI_*` und die Variablen, die sie deklariert (`access.env`); Container-Actions bekommen denselben gefilterten Satz |
| Secrets | CI/CD-Variablen, verschlüsselte Werte im Repository, siehe [Secret-Verwaltung](secret-management.md) |
| Secrets in Logs | bekannte Secret-Werte werden in Logs und Reports ersetzt, siehe [Log-Schwärzung](redaction.md) |
| Secrets zur Planzeit | Regeln sehen geheime CI-Variablen nur als `***`, ihre Werte gelangen nie in den Plan |
| Token-Scopes | Scopes des GitHub-`GITHUB_TOKEN` pro Job aus `access.resources`; keine Schreib-Scopes bei Pull Requests ([GitHub](../app/github.md#job-permissions)) |
| OIDC-Tokens | nur Jobs, die `access.idTokens` deklarieren, bekommen eins (GitLab `id_tokens`, GitHub `id-token: write`) |
| Signierschlüssel | GPG- und Sigstore-Signierung sind sich ausschließende Zweige zur Planzeit, ein Schlüssel erreicht nie den anderen Job |
| Isolierte Renders | der Generator ignoriert beim Rendern eines Projekts seine eigene Prozessumgebung und `.env` |

## Netzwerk-Allowlists {#network-allow-lists}

Jeder Step hat eine Netzwerk-Allowlist, die beim Rendern der Pipeline festgelegt wird:

- die Hosts in `access.network` der Action,
- Hosts von Modul-Repositorys (z. B. Maven-Repositorys aus der Build-Datei),
- der Host der Werte von `NetworkURL`-Variablen zur Planzeit (nur nicht geheime Variablen; Werte mit
  `${...}`-Referenzen werden mit einer Warnung verworfen),
- die globale Allowlist der Plattform (GitHub / GitLab, ghcr.io, Keyserver, ...),
- mit [Registry-Mirrors](../app/operator-config.md) werden Upstream-Registries durch den Mirror ersetzt.

Einträge sind `host:port`, `*.domain:port`, `ip:port` oder CIDR. Ein Eintrag kann HTTP-Anfragen einschränken
(`type: http` mit Methoden- / Pfadregeln, z. B. ghcr.io nur lesend), rohes TCP erlauben (`type: tcp`) oder private
Adressen erlauben (`allowedIPs`). Das Format ist unter [Egress-Policy](egress-policy.md) beschrieben.

Durchsetzung:

| Plattform | Durchsetzung |
| --- | --- |
| GitHub | [harden-runner](https://github.com/step-security/harden-runner) `egress-policy: block` mit `allowed-endpoints` (nur der Host-Teil) |
| GitLab | der eingebaute [Egress-Filter](egress-filter.md), standardmäßig `block` (`CID_EGRESS_FILTER` ändert den Modus) |
| Lokal | `cid plan execute --egress-filter audit|block` |

Dass die Allowlist beim Rendern festgelegt wird, ist Absicht: Ein Projekt kann sie zur Laufzeit nicht erweitern, und
Änderungen werden im geprüften MR sichtbar.

## Supply Chain {#supply-chain}

Fixiertes und geprüftes Tooling, Provenance, SBOMs und Signierung: siehe
[Supply-Chain-Sicherheit](../supply-chain/index.md).

## Scans {#scanning}

Secret-Scans der git-Historie, SAST sowie Scans auf Abhängigkeits-Schwachstellen und Fehlkonfigurationen laufen in
jeder Pipeline, siehe [Sicherheits- und Qualitätsscans](../actions/scanning.md).
