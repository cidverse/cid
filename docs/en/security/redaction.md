# Log Redaction

CID replaces known secret values in everything it prints or stores as text, so a secret that a tool echoes doesn't end
up in the CI log or in a report.

## What is protected

| Value | When |
| --- | --- |
| Variables an action declares as secret (`secret: true` in `access.env`) | when the action runs |
| Decoded `ENC[base64:...]` / `ENC[pgp:...]` values | when they are decoded, see [Secret management](secret-management.md#encoded-and-encrypted-values) |
| `CID_SECRET_PGP_PRIVATE_KEY`, `CID_SECRET_PGP_PRIVATE_KEY_PASSWORD` | always |
| Variables whose **name** suggests a credential: contains `KEY`, `USER`, `PASS`, `PRIVATE`, `TOKEN`, `SECRET`, `AUTH`, `CREDENTIAL`, `JWT` or `CERT` | at startup, for values of 6 or more characters; `NCI_*`, `USER`, `USERNAME`, `LOGNAME`, `USERPROFILE`, `GPG_TTY` and `SSH_AUTH_SOCK` are excluded |
| Registry mirror credentials | when the step runs, see [Operator configuration](../app/operator-config.md#credentials) |

Each value is also protected in its JSON and XML escaped forms, so it is found in reports as well, and in its base64
and hex (lower and upper case) encodings. A value that is valid base64 is protected decoded as well.

## Where it applies

- output of every command CID runs: host, container and Nix executables, container actions,
- logged command lines,
- text reports stored as artifacts (artifact type `report`, e.g. JUnit, SARIF),
- provenance statements,
- output of the CLI (`cid info`, tables).

## Limits

- Only exact values and the forms above are found. A secret that is encoded as part of a longer value (e.g. base64 of
  `user:token`), split across lines (e.g. `xxd -p` wraps every 30 bytes) or otherwise transformed (URL-encoded) is not.
- Binary content and artifacts other than reports are not redacted.
- App renders (`cid app-run`, `cid app-server`) don't register project values, so renders of different repositories
  don't affect each other.

Redaction is a safety net, not a guarantee: don't print secrets on purpose.
