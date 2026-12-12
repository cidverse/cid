# Secret-Verwaltung

Actions bekommen Secrets (Tokens, Passwörter, Signierschlüssel, kubeconfigs) als Umgebungsvariablen. Diese Seite
beschreibt, woher sie kommen können und wie man sie kodiert oder verschlüsselt ablegt. Wie CID sie aus Logs
heraushält, steht unter [Log-Schwärzung](redaction.md).

## Quellen {#sources}

| Quelle | Verwendung | Hinweise |
| --- | --- | --- |
| CI/CD-Variablen | die meisten Secrets | GitHub: **Secrets** von Repository / Organisation / Environment; GitLab: maskierte, geschützte Projekt- / Gruppenvariablen |
| `env:` der `cid.yml` | ins Repository committete Werte | für Secrets nur mit [Verschlüsselung](#encoded-and-encrypted-values) |
| `.env` im Arbeitsverzeichnis | lokale Läufe | von App-Renders ignoriert |
| Deployment-Dateien (`.env-common`, `.env-<environment>`) | Einstellungen und Secrets eines [Deployments](../actions/helm.md#deployment-modules) | neben dem Deployment committet, Secrets verschlüsseln |

Vorrang (höchster zuerst): Prozessumgebung (CI/CD-Variablen), `.env`, `cid.yml`. Bei Deployments haben
CI/CD-Variablen Vorrang vor den Deployment-Dateien. Siehe
[Projektkonfiguration](../configuration/project-config.md#environment-priority).

Eine Action bekommt nur die Variablen, die sie deklariert; deklarierte Secrets werden an erzeugte GitHub-Jobs aus
`secrets.*` übergeben. Siehe [Umgebungsvariablen](../configuration/environment-variables.md#action-environment). Lege
Release- und Deployment-Secrets in Environments ab, nicht auf Repository-Ebene: siehe
[Geschützte Environments](environments.md).

## Kodierte und verschlüsselte Werte {#encoded-and-encrypted-values}

Jeder Wert aus den obigen Quellen kann eingepackt werden:

| Wert | Ergebnis |
| --- | --- |
| `ENC[base64:<data>]` | base64-dekodiert: für Werte mit Zeilenumbrüchen oder Sonderzeichen, **kein** Schutz |
| `ENC[pgp:<message>]` | mit einem OpenPGP-Schlüssel entschlüsselt; `<message>` ist eine ASCII-armored PGP-Nachricht oder deren base64-Kodierung |

Dekodierte Werte werden in Logs immer [geschwärzt](redaction.md). Ein Wert in einer Deployment-Datei, der sich nicht
dekodieren lässt, lässt den Step scheitern.

### Mit OpenPGP verschlüsseln {#encrypting-with-openpgp}

Der private Schlüssel wird dem CI-Job bereitgestellt; die verschlüsselten Werte können committet werden:

| Variable | Beschreibung |
| --- | --- |
| `CID_SECRET_PGP_PRIVATE_KEY` | ASCII-armored privater Schlüssel (geheime CI/CD-Variable) |
| `CID_SECRET_PGP_PRIVATE_KEY_PASSWORD` | seine Passphrase, falls vorhanden (geheime CI/CD-Variable) |

Ohne `CID_SECRET_PGP_PRIVATE_KEY` werden `ENC[pgp:...]`-Werte unverändert weitergegeben.

```bash
# once: a dedicated key for the project, its private part becomes CID_SECRET_PGP_PRIVATE_KEY
gpg --quick-generate-key "my-project-ci" default encrypt never
gpg --armor --export-secret-keys my-project-ci

# per value: encrypt for that key and store the result as ENC[pgp:<output>]
printf '%s' 'the-secret' | gpg --encrypt --armor --recipient my-project-ci | base64 -w0
```

```dotenv
# deployment/.env-release-production
DEPLOYMENT_NAMESPACE=shop
DATABASE_PASSWORD=ENC[pgp:LS0tLS1CRUdJTiBQR1AgTUVTU0FHRS0tLS0t...]
```

Jeder mit dem öffentlichen Schlüssel kann Werte hinzufügen oder rotieren; nur der CI-Job kann sie lesen.

[Regeln](../concepts/rules.md#plan-time-vs-runtime) sehen geheime CI/CD-Variablen nur als `***`: Ob ein Secret gesetzt
ist, kann eine Action aktivieren, sein Wert gelangt nie in den Plan oder die erzeugten CI-Dateien. Schlüssel für die
Release-Signierung (`GPG_PRIVATE_KEY`, `MAVEN_GPG_SIGN_*`) sind gewöhnliche geheime Variablen, siehe
[Signierung](../supply-chain/signing.md).
