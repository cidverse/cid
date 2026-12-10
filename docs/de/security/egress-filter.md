# Egress-Filter

Der eingebaute Egress-Filter beschränkt den gesamten Netzwerkverkehr eines CI-Jobs, einschließlich der
Container, die er startet, auf die Allowlist des Steps. Alles andere wird blockiert (`block`) oder nur gemeldet
(`audit`).

So setzt CID Netzwerk-Allowlists auf **GitLab** durch, und er ist in jeder erzeugten GitLab-Pipeline
**im Modus `block` aktiv** (podman-Runtime). Auf **GitHub** nutzt CID stattdessen
[harden-runner](https://github.com/step-security/harden-runner) mit denselben Allowlists (siehe
[Sicherheit](index.md#network-allow-lists)). Lokal ist er aus, solange du nicht `--egress-filter` übergibst.

Das Format der Allowlist beschreibt [Egress-Policy](egress-policy.md), die Funktionsweise des Filters
[Interna des Egress-Filters](egress-internals.md).

## Konfiguration {#configuration}

| Wo | Standard | Wie ändern |
| --- | --- | --- |
| Erzeugte GitLab-Pipelines (podman-Runtime) | `block` | Betreiber: `cid app-run --egress-filter off|audit|block` oder `CID_EGRESS_FILTER` in der Umgebung von app-run (`cid app-server` rendert immer den Standard); Projekt: eine CI/CD-Variable `CID_EGRESS_FILTER` |
| Erzeugte GitLab-Pipelines (docker-Runtime) | nicht gerendert | der Filter sieht keine Container im dind-Service |
| Jedes `plan execute` | `off` | `--egress-filter audit|block` (Standard `$CID_EGRESS_FILTER`) |

Modi:

- `off`: kein Filter.
- `audit`: alles ist erlaubt, Anfragen außerhalb der Policy werden gemeldet. Der Audit-Modus lässt nie eine Pipeline
  scheitern: Kann der Filter nicht starten, läuft der Step trotzdem mit einer Warnung.
- `block`: Anfragen außerhalb der Policy werden abgelehnt. Kann der Filter nicht starten, scheitert der Job, ohne den
  Step auszuführen.

## Verwendung {#usage}

Der Filter läuft als Teil der Step-Ausführung:

```bash
cid plan execute --state-file .cid/state-gitlab.json --state-wf-name main --step <slug> --egress-filter block
```

Die Flags `--egress-*` stehen in der [CLI-Referenz](../cli/index.md#plan).

Die Policy setzt sich zusammen aus:

- den deklarierten Netzwerkzugriffen der ausgeführten Steps (`access.network`, Modul-Repositorys,
  `NetworkURL`-Variablen, [Registry-Mirrors](../app/operator-config.md)),
- der globalen Allowlist des Workflows (in der State-Datei gespeichert),
- den Hosts von CI-Server und Registry (`CI_SERVER_HOST`, `CI_REGISTRY`), die auch auf private Adressen auflösen
  dürfen,
- `--egress-allow`-Einträgen und Policy-Dateien.

`plan execute` startet sich selbst als Kindprozess unter dem Filter neu, weil ein fehlschlagender Step den Prozess
beendet und der Filter immer aufgeräumt werden muss.

## Voraussetzungen {#requirements}

- root / `CAP_NET_ADMIN` im Network Namespace des Jobs: ein **privilegierter** GitLab-Job-Container,
- `nft` (nftables) oder als Fallback `iptables` / `ip6tables`,
- podman-Runtime; verschachtelte Container müssen den Network Namespace des Hosts nutzen (`netns=host`, der Standard
  des Images `quay.io/podman/stable`).

Unter dem Filter verlieren die Befehle und Container, die ein Step startet, die Capabilities, mit denen sie ihn
abschalten oder umgehen könnten, und setuid-Binaries wie `sudo` funktionieren nicht mehr. Tools, die diese
Capabilities brauchen (root-`buildah` / -`podman`, sandboxed root-`nix`-Builds), scheitern, siehe
[Härtung](egress-internals.md#hardening).

## Verkehrsübersicht (`egress.json`) {#traffic-summary-egressjson}

Wenn der Filter stoppt, schreibt `cid plan execute` für jeden Step, der darunter lief, `.dist/<step-slug>/egress.json`.
Die Datei wird mit den Artefakten des Steps hochgeladen. Wiederholte Anfragen werden zusammengefasst (`count`, `time` /
`last_seen`):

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

| Feld | Inhalt |
| --- | --- |
| `rules` | erlaubter Verkehr, gruppiert nach dem Policy-Eintrag, der ihn erlaubt hat (Kurzform). Weitergeleitete Verbindungen werden pro Host / Port aufgeführt; inspizierte und unverschlüsselte HTTP-Anfragen pro Methode / Pfad (höchstens 100 pro Regel, der Rest wird in `other` gezählt). |
| `denied` | alles außerhalb der Policy, blockiert oder im Audit-Modus durchgelassen (dieselben Ereignisse wie `--egress-report-file`) |
| `unused` | Hostname-Einträge ohne Verkehr, Kandidaten zum Verschärfen der Policy. Statische IP- / CIDR-Einträge akzeptiert die Firewall, sie werden nie beobachtet. |
| `tamper` | während des Laufs erkannte Firewall-Änderungen, siehe [Manipulationserkennung](egress-internals.md#tamper-detection) |

Erzeugte CI-Jobs führen jeweils einen Step aus. Teilen sich mehrere Steps einen Filterlauf (lokales `plan execute`),
deckt jede Datei alle davon ab (`steps`).

Um die Hosts zu finden, die ein Step braucht, führ ihn im Modus `audit` aus und lies `denied`.

## Bekannte Einschränkungen {#known-limitations}

- **Server-gerenderte GitLab-Pipelines** (`cid app-server`, `--plan-env`) tragen die globale Allowlist des Workflows
  nicht mit, nur die eigenen Einträge der Steps und die Hosts von CI-Server / Registry.
- **Pulls von Container-Images**: CDN-Hosts von Registries, die podman nutzt (z. B. `cdn01.quay.io`,
  `production.cloudflare.docker.com`), sind nicht Teil des Plans.
- **docker-Runtime** (Docker-in-Docker-Service) wird nicht unterstützt: Container laufen im Network Namespace des
  Services.
- **IPv6-Hostnamen**: AAAA-Antworten werden unterdrückt, reine IPv6-Ziele sind per Name also nicht erreichbar.
  Statische IPv6-Einträge funktionieren.
- **UDP** zu erlaubten Hostnamen wird abgelehnt; HTTP/3- / QUIC-Clients fallen auf TCP zurück.
- **Inspizierte Endpunkte** (`type: http`): WebSockets über HTTP/2 (RFC 8441) und unverschlüsseltes HTTP/2 (h2c)
  werden nicht unterstützt; HTTP/1.1-Upgrades schon. Tools mit fixiertem Trust Store (z. B. ein vom Build gesetzter
  `javax.net.ssl.trustStore`) vertrauen der Inspection-CA nicht.
- **Domain Fronting** (erlaubte SNI, anderer `Host` innerhalb von TLS) wird nur bei Einträgen vom `type: http`
  erkannt. Mit Encrypted Client Hello wird die äußere SNI geprüft.
- **Server-first-Protokolle** (z. B. SSH) werden über eine Heuristik erkannt (Portliste, Timeout 2 s); `type: tcp`
  überspringt sie.
- **Upstream-Verbindungsaufbau** probiert Adressen der Reihe nach (IPv4 zuerst), kein Happy Eyeballs.
- **Audit-Modus bei gesprächigen APIs** kann viele HTTP-Einträge erzeugen (pro Pfad dedupliziert).
- **Root im Job-Container** außerhalb von CID (z. B. das Job-Skript vor `cid plan execute`) kann die Regeln entfernen;
  von CID gestartete lokale Befehle laufen weiterhin als root, aber ohne die entzogenen Capabilities, siehe
  [Vertrauensmodell](egress-internals.md#trust-model).
- Ein Symlink `resolv.conf` (systemd-Stub) wird an seinem Ziel umgeschrieben.
