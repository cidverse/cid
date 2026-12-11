# Log-Schwärzung

CID ersetzt bekannte Secret-Werte in allem, was es als Text ausgibt oder speichert, sodass ein Secret, das ein Tool
ausgibt, nicht im CI-Log oder in einem Report landet.

## Was geschützt ist {#what-is-protected}

| Wert | Wann |
| --- | --- |
| Variablen, die eine Action als Secret deklariert (`secret: true` in `access.env`) | wenn die Action läuft |
| Dekodierte `ENC[base64:...]`- / `ENC[pgp:...]`-Werte | wenn sie dekodiert werden, siehe [Secret-Verwaltung](secret-management.md#encoded-and-encrypted-values) |
| `CID_SECRET_PGP_PRIVATE_KEY`, `CID_SECRET_PGP_PRIVATE_KEY_PASSWORD` | immer |
| Variablen, deren **Name** auf Zugangsdaten hindeutet: enthält `KEY`, `USER`, `PASS`, `PRIVATE`, `TOKEN`, `SECRET`, `AUTH`, `CREDENTIAL`, `JWT` oder `CERT` | beim Start, für Werte ab 6 Zeichen; ausgenommen sind `NCI_*`, `USER`, `USERNAME`, `LOGNAME`, `USERPROFILE`, `GPG_TTY` und `SSH_AUTH_SOCK` |
| Zugangsdaten von Registry-Mirrors | wenn der Step läuft, siehe [App-Konfiguration](../app/operator-config.md#credentials) |

Jeder Wert ist auch in seiner JSON- und XML-escapten Form geschützt, sodass er auch in Reports gefunden wird, sowie in
seiner Base64- und Hex-Kodierung (Klein- und Großbuchstaben). Ein Wert, der gültiges Base64 ist, ist auch dekodiert
geschützt.

## Wo es greift {#where-it-applies}

- Ausgabe jedes Befehls, den CID ausführt: Host-, Container- und Nix-Executables, Container-Actions,
- protokollierte Befehlszeilen,
- als Artefakte gespeicherte Text-Reports (Artefakttyp `report`, z. B. JUnit, SARIF),
- Provenance-Statements,
- Ausgabe der CLI (`cid info`, Tabellen).

## Grenzen {#limits}

- Nur exakte Werte und die oben genannten Formen werden gefunden. Ein Secret, das als Teil eines längeren Werts kodiert
  ist (z. B. Base64 von `user:token`), über Zeilen verteilt (z. B. bricht `xxd -p` alle 30 Bytes um) oder anders
  umgeformt ist (URL-kodiert), nicht.
- Binärinhalte und Artefakte außer Reports werden nicht geschwärzt.
- App-Renders (`cid app-run`, `cid app-server`) registrieren keine Projektwerte, sodass sich Renders verschiedener
  Repositorys nicht gegenseitig beeinflussen.

Die Schwärzung ist ein Sicherheitsnetz, keine Garantie: Gib Secrets nicht absichtlich aus.
