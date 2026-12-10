# Interna des Egress-Filters

Wie der [Egress-Filter](egress-filter.md) die [Policy](egress-policy.md) innerhalb eines Jobs durchsetzt.

## Funktionsweise {#how-it-works}

```
inside the job network namespace (job container + nested podman containers with netns=host):

  process ──1. DNS query────────────► DNS proxy (127.0.0.1:53) ──allowed names──► upstream DNS
  process ◄─2. synthetic 198.18.x.y── DNS proxy
  process ──3. TCP 198.18.x.y:443───► nft nat redirect ──► proxy (127.0.0.1:15001) ──4. real address──► server
  process ──anything else───────────► nft filter: log + reject ──NFLOG──► report

upstream DNS queries and proxy connections use a marked socket that the firewall lets through
```

1. **DNS-Proxy** (`dnsproxy`): `resolv.conf` zeigt auf einen lokalen DNS-Server. Nicht erlaubte Namen bekommen
   `NXDOMAIN` (Block-Modus). Erlaubte Namen werden mit einer **synthetischen Adresse** aus `198.18.0.0/15` beantwortet
   (RFC 2544, wird nie geroutet), die pro Name stabil ist. AAAA- / HTTPS- / SVCB-Antworten sind leer, sodass Clients
   die Zuordnung nicht umgehen können. Andere Abfragetypen werden an die ursprünglichen Nameserver weitergeleitet.
2. **Firewall** (`firewall`): eine eigene nftables-Tabelle `inet cid_egress` (iptables-Chain `CID-EGRESS` als
   Fallback), eingehängt in `output` und `forward`:
   - TCP in den synthetischen Bereich wird (`nat`) auf den transparenten Proxy umgeleitet,
   - Loopback (per Interface **und** per Ziel `127.0.0.0/8` / `::1`, weil der Filter-Hook nach dem nat-Redirect noch
     das ursprüngliche Ausgangs-Interface sieht), bestehende Verbindungen und die eigenen Upstream-Verbindungen des
     Filters (Socket-Mark `0xc1d0`) dürfen passieren,
   - IPv6-Neighbor-Discovery / MLD-Reports an `fe80::/10` / `ff02::/16` passieren ohne Meldung (vom Kernel erzeugt,
     nötig, um das Gateway zu erreichen),
   - statische IP- / CIDR-Einträge der Policy passieren,
   - alles andere wird über `NFLOG` protokolliert und abgelehnt (TCP-Reset / ICMP).

   Die Einrichtung ist ein atomares `nft -f -`-Skript, der Abbau ist `delete table`. Andere Tabellen werden nie
   angefasst.
3. **Transparenter Proxy** (`proxy`): liest das ursprüngliche Ziel (`SO_ORIGINAL_DST`), bildet die synthetische
   Adresse zurück auf den Hostnamen ab, prüft Hostname und Port gegen die Policy, löst die **echte** Adresse selbst auf
   und verbindet sich über einen markierten Socket. Weil die Firewall nur den Proxy durchlässt, erlaubt das Freigeben
   eines Namens nie andere Namen, die sich seine (CDN-)Adresse teilen. Pro Verbindung:
   - **TLS**: Die SNI aus dem ClientHello muss zum Hostnamen passen. Einfache Endpunkte werden ohne Entschlüsselung
     weitergeleitet.
   - **Unverschlüsseltes HTTP**: Der `Host`-Header muss zum Hostnamen passen.
   - **`type: http`**: TLS wird mit der [Inspection-CA](egress-policy.md#inspection-ca) terminiert, jede Anfrage wird
     gegen die Regeln des Eintrags geprüft, erlaubte Anfragen leitet ein Reverse Proxy weiter.
   - **Andere Protokolle** / `type: tcp`: unverändert weitergeleitet (Server-first-Protokolle wie SSH werden über Port
     / Timeout erkannt).
4. **Adressschutz** (`policy.AddressGuard`): Aufgelöste Adressen werden vor dem Verbinden geprüft. Loopback-,
   Link-Local- (inklusive des Cloud-Metadatendienstes `169.254.169.254`), unspezifizierte und Multicast-Adressen
   werden immer abgelehnt; private / CGNAT-Bereiche nur über `allowed-ips` oder einen statischen CIDR-Eintrag. Die
   Hosts von CI-Server / Registry dürfen immer auf private Adressen auflösen (selbst betriebene Instanzen). Das
   verhindert DNS-Rebinding / SSRF über einen erlaubten Namen.
5. **Manipulationserkennung**: siehe [unten](#tamper-detection).
6. **Reporting** (`report`): DNS-Abfragen, Verbindungen und HTTP-Anfragen außerhalb der Policy werden einmal (mit
   Zählern) protokolliert, an die `--egress-report-file` (JSON Lines) angehängt und beim Herunterfahren
   zusammengefasst. Direkte Verbindungen, die DNS umgehen (fest kodierte IPs), werden über `NFLOG` gemeldet.

### Aufräumen und Wiederherstellung nach Abstürzen {#cleanup-and-crash-recovery}

Alle Änderungen (Firewall-Regeln, `resolv.conf`, Trust-Bundles) werden beim Herunterfahren zurückgenommen. SIGINT /
SIGTERM werden an den Step-Prozess weitergeleitet, und der Filter wird erst entfernt, nachdem dieser beendet ist, sodass
der Step nie ungefiltert läuft. Wird der Prozess hart beendet (SIGKILL / OOM), stellt der nächste Lauf den Zustand
wieder her: Die nftables-Tabelle / iptables-Chains werden neu angelegt, `resolv.conf` wird aus ihrem Backup
(`/etc/resolv.conf.cid-egress.bak`) wiederhergestellt, und übrig gebliebene Inspection-CAs werden aus den
Trust-Bundles entfernt.

## Manipulationserkennung {#tamper-detection}

Direkt nach der Einrichtung macht der Filter einen Snapshot des gesamten Regelwerks (`nft -s list ruleset` oder
`iptables -S` / `ip6tables -S` der Tabellen `filter`, `nat`, `mangle` und `raw`) und vergleicht ihn jede Sekunde.
Andere Tabellen sind einbezogen, weil Regeln dort die Egress-Chain umgehen können (Socket-Mark setzen, vor dem Sprung
akzeptieren). Bei jeder Änderung oder wenn die Regeln dreimal hintereinander nicht gelesen werden können:

- `block`: Der Step und alle seine Nachfahren-Prozesse werden beendet, `cid plan execute` scheitert, und die Regeln
  bleiben beim Herunterfahren bestehen (jeglicher Egress bleibt bis zum Ende des Jobs blockiert).
- `audit`: Die Änderung wird gemeldet, der Step läuft weiter.

Die Änderung (hinzugefügte / entfernte Zeilen) wird protokolliert und in `egress.json` (`tamper`) geschrieben. Das ist
Erkennung, kein Schutz: Root im Step kann zwischen zwei Prüfungen handeln oder die Binaries `nft` / `iptables`
ersetzen. Prozesse, die sich selbst abgelöst haben (`conmon` von podman), werden nicht beendet; in CI enden sie mit dem
Job-Container. Verschachtelte Container dürfen die Firewall ebenfalls nicht ändern: Mit `netns=host` (wie von
`quay.io/podman/stable` gesetzt) tun sie das nicht, ein Bridge-Netzwerk würde netavark-Regeln hinzufügen und die
Erkennung auslösen.

## Härtung {#hardening}

CID selbst behält seine Privilegien (es verwaltet den Filter und startet podman). Die Prozesse, die es startet,
verlieren die Capabilities, die Container-Ausbrüche ermöglichen oder den Filter abschalten / umgehen könnten:
`NET_ADMIN`, `NET_RAW`, `SYS_ADMIN`, `SYS_MODULE`, `SYS_RAWIO`, `DAC_READ_SEARCH`, `SYS_PTRACE`, `BPF`, `PERFMON`
(`hardening.DroppedCapabilities`). `NET_RAW` ist für sich allein relevant: Es genügt, um `SO_MARK` zu setzen, die
Markierung, die die Firewall durchlässt.

| Gestarteter Prozess | Härtung |
| --- | --- |
| Container (Executables, Container-Actions) | **immer**, mit oder ohne Filter: `--cap-drop=<cap>` für jede Capability und `--security-opt=no-new-privileges` (setuid-Binaries wie `sudo` im Image funktionieren nicht mehr). Images, die im Katalog `privileged` oder eine dieser Capabilities anfordern, werden nie gestartet. |
| Lokale Befehle (Host- / Nix-Executables) | **nur unter dem Filter** (ohne ihn ist CID meist nicht root, und `no_new_privs` würde `sudo` auf Entwicklerrechnern kaputtmachen). Gestartet über einen Exec-Shim (`cid __cid-egress-exec <mode> <path> -- <argv...>`), der die Capabilities aus Bounding-, Inheritable- und Ambient-Set entfernt, `no_new_privs` setzt und den Befehl ausführt. Im Block-Modus läuft der Befehl nicht, wenn das scheitert (Exit `126`), der Audit-Modus führt ihn mit einer Warnung aus. |

Unter dem Filter bekommt das Kind-`cid plan execute` `CID_EGRESS_FILTER_ACTIVE=<mode>`.

## Vertrauensmodell {#trust-model}

CID ist vertrauenswürdig, alles, was es startet, nicht. Unter dem Filter gestartete Prozesse laufen ohne die
Capabilities, um die Regeln zu ändern oder die Umgehungs-Markierung zu setzen; Änderungen werden ohnehin erkannt
(Manipulationserkennung).

Verbleibende Lücken:

- Root im Job-Container außerhalb von CID (z. B. das eigene Skript des Jobs vor `cid plan execute`) kann die Regeln
  entfernen.
- Lokale Befehle laufen weiterhin als root ohne diese Capabilities: Sie können CID beenden (der Filter schlägt dann
  geschlossen fehl) und beliebige Dateien schreiben, z. B. ein Binary ersetzen, das CID später mit vollen Rechten
  ausführt.

## Pakete {#packages}

| Paket | Zuständigkeit |
| --- | --- |
| `egress` | `Run` / `Config`: verbindet alles, geordnetes Aufräumen; `RunCommand`: führt einen Befehl unter dem Filter aus (Signalweiterleitung, Aufräumen nach dem Ende) |
| `policy` | Modi, Endpunkte / Allowlist, YAML-Policy-Datei, Auswertung der HTTP-Regeln, Adressschutz |
| `report` | Ereignisse, Deduplizierung, JSON-Lines-Report, Zusammenfassung |
| `synthetic` | Pool synthetischer Adressen |
| `dnsproxy` | DNS-Server (synthetische Antworten), Upstream-Auflösung mit Cache, `resolv.conf` |
| `firewall` | Backend-Auswahl, nftables- + iptables-Backends, NFLOG-Leser, Socket-Mark, Überwachung des Regelwerks |
| `proxy` | transparenter Proxy: SNI- / Host-Prüfungen, TLS-Terminierung, HTTP/1.1- + HTTP/2-Prüfung, Weiterleitung |
| `ca` | ephemere Inspection-CA, Installation / Wiederherstellung der System-Trust-Bundles, Java-Truststore |
| `hardening` | entzogene Capabilities, Container-Argumente, Exec-Shim für lokale Befehle |

Firewall-Backends nehmen einen expliziten Befehls- / Skript-Runner (`firewall.ExecRunner`, `firewall.ExecNFT`) ohne
Standardwert, sodass Tests den Host nicht versehentlich verändern können; alle Tests laufen ohne Privilegien. Die
Socket-Mark (`0xc1d0`) und die NFLOG-Gruppe (`1043`) sind konfigurierbar, werden aber nicht auf Kollisionen geprüft.
