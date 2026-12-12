# Erste Schritte auf github.com

Diese Anleitung richtet ein Repository auf github.com mit der verwalteten CID App ein, von der Installation der App bis
zum ersten Release, einschließlich der empfohlenen Sicherheitseinstellungen. Jeder Schritt verweist auf die
Referenzseite mit den Details. Was CID ausführt und wie du es konfigurierst, steht in der [Übersicht](index.md).

## Actions-Einstellungen vorbereiten {#prepare-the-actions-settings}

Settings → Actions → General. Erledige das zuerst, damit die CID-Workflows schon im ersten Pull Request laufen:

| Einstellung | Wert |
| --- | --- |
| Actions permissions | *Allow selected actions and reusable workflows*: von GitHub erstellte Actions und `step-security/harden-runner@*` |
| Require actions to be pinned to a full-length commit SHA | an |
| Fork pull request workflows | *Require approval for all external contributors* |
| Workflow permissions | *Read repository contents and packages permissions* |
| Allow GitHub Actions to create and approve pull requests | aus |

**Require actions to be pinned to a full-length commit SHA** (eine Checkbox unter den erlaubten Actions) lässt GitHub
jedes `uses:` ablehnen, das auf einen Tag oder Branch verweist. Ein Tag lässt sich jederzeit auf Schadcode umbiegen, wie
bei der Kompromittierung von `tj-actions/changed-files`; ein Commit-SHA nicht. Das gilt auch für von Hand geschriebene
Workflows neben denen von CID.

CID pinnt jede Action per Commit-Hash und vergibt Schreibrechte pro Job, diese Einstellungen schränken es also nicht ein.
In einer Organisation setzt du sie einmal in den Organisationseinstellungen. Details:
[Actions-Einstellungen](../security/github.md#actions-settings).

## App installieren {#install-the-app}

Installiere die GitHub App [CID workflow generator](https://github.com/apps/cid-workflow) für dein Konto oder deine
Organisation, für alle oder nur ausgewählte Repositorys.

Zum Beenden deinstallierst du die App oder entfernst das Repository aus ihrer Auswahl; die erzeugten Dateien bleiben,
bis du sie löschst.

## Pull Request prüfen und mergen {#review-and-merge-the-pull-request}

CID öffnet einen Pull Request vom Branch `ci/cid-workflow-<cid-version>` mit `.github/workflows/cid-*.yml`,
`.cid/state-github.json` und `.cid/scripts/install.sh`. Prüfe ihn wie jede andere Änderung: Die State-Datei listet
jeden Step mit seinen Tools, Variablen, Netzwerkzugriffen und Berechtigungen. Dann merge ihn.

Spätere CID-Versionen und Repository-Änderungen kommen als neue oder aktualisierte Pull Requests, siehe
[Der Pull / Merge Request von CID](index.md#the-cid-pull--merge-request).

## Repository absichern {#secure-the-repository}

Release-Secrets und das Recht, ein Release zu veröffentlichen, sind das Ziel eines Angreifers. Die folgenden
Einstellungen stellen sicher, dass nur geprüfter Code auf den Default-Branch kommt, nur Release-Verantwortliche ein
Release starten und nur Release-Jobs die Release-Secrets lesen. Nutze durchgehend **Rulesets**; in einer Organisation
definierst du sie einmal für alle Repositorys.

Die Branch- und Tag-Rulesets unten lassen sich importieren statt von Hand einrichten: Datei herunterladen, dann Settings
→ Rules → Rulesets → New ruleset → **Import a ruleset**. In den Organisationseinstellungen (Repository → Rulesets)
funktioniert der Import genauso; die Ziel-Repositorys wählst du danach aus.

### Branch-Ruleset {#branch-ruleset}

Settings → Rules → Rulesets → New ruleset → **New branch ruleset**, Ziel *Include default branch*, oder
<a href="/rulesets/github-branch-ruleset.json" download>github-branch-ruleset.json</a> importieren:

- **Restrict deletions**, **Block force pushes**, **Require linear history**
- **Require a pull request before merging** mit mindestens einer Freigabe, *Dismiss stale pull request approvals*,
  *Require review from Code Owners* und *Require approval of the most recent reviewable push*
- Ein `CODEOWNERS`-Eintrag für `/.github/` und `/.cid/`, damit Workflow-Änderungen eine Freigabe der Owner brauchen
- **Require status checks to pass**: die Jobs des CID-Pull-Request-Workflows. Sie lassen sich erst auswählen, nachdem
  sie einmal gelaufen sind, füge sie also nach dem ersten Pull Request hinzu (nicht Teil der Importdatei, die Jobnamen
  hängen vom Repository ab).

Lass die Bypass list leer. Mit nur einem Maintainer kann niemand deine Pull Requests freigeben: Importiere stattdessen
<a href="/rulesets/github-branch-ruleset-single-maintainer.json" download>github-branch-ruleset-single-maintainer.json</a>, das der Rolle *Admin* erlaubt, Pull Requests ohne Freigabe zu mergen (direkte
Pushes bleiben blockiert). Füge die CID App (*For pull requests only*) nur hinzu, wenn CID seine Pull Requests
[automatisch mergen](../app/index.md#auto-merge) soll. Details: [Branch-Ruleset](../security/github.md#branch-ruleset).

### Tag-Rulesets {#tag-rulesets}

Die Bypass list gilt für alle Regeln eines Rulesets, Release-Tags brauchen daher zwei: Settings → Rules → Rulesets → New
ruleset → **New tag ruleset**, beide für die Tags `v*`.

| Ruleset | Regeln | Bypass list | Import |
| --- | --- | --- | --- |
| Schutz | **Restrict updates**, **Restrict deletions**, **Block force pushes** | leer | <a href="/rulesets/github-tag-protection-ruleset.json" download>github-tag-protection-ruleset.json</a> |
| Erstellung | **Restrict creations** | Rollen *Maintain* und *Admin* (oder ein Release-Team) | <a href="/rulesets/github-tag-creation-ruleset.json" download>github-tag-creation-ruleset.json</a> |

Ein gepushter `v*`-Tag startet den Release-Workflow, ohne diese Rulesets kann also jeder mit Schreibrechten ein Release
veröffentlichen. Ein veröffentlichter Release-Tag lässt sich von niemandem verschieben oder löschen; ein fehlerhaftes
Release behebst du mit einer neuen Version. Details: [Tag-Rulesets](../security/github.md#tag-rulesets).

### Release-Environment {#release-environment}

Settings → Environments → **New environment** `release`:

1. **Deployment branches and tags**: *Selected branches and tags*, Tag-Regel `v*` hinzufügen.
2. **Environment secrets**: die Release-Secrets anlegen, z. B. `GPG_PRIVATE_KEY`, `GPG_PASSPHRASE`, `MAVEN_*`,
   Registry- und Publishing-Tokens.
3. Die Kopien dieser Secrets auf Repository- und Organisationsebene löschen: Sie bleiben für jeden Workflow auf jedem
   Branch lesbar.
4. Optional **Required reviewers** hinzufügen, um jedes Release freizugeben.

CID bindet Release-Steps nur an `release`, wenn das Environment existiert und der Step eine seiner Variablen nutzt, lege
es also vor dem nächsten Rendern an. Lege die Environments `main` / `nightly` genauso an (Deployment-Branch: der Default-Branch),
falls Main- oder Nightly-Steps Secrets brauchen (z. B. Snapshot-Publishing), und ein Environment pro Deployment-Ziel (`staging`, `production`, ...).

Secrets, die der Pull-Request-Workflow braucht, z. B. `SONAR_TOKEN`, bleiben auf Repository-Ebene. Details:
[Geschützte Environments](../security/environments.md#github).

### Allgemeine Einstellungen {#general-settings}

Settings → General:

- **Commits → Allow comments on individual commits**: aus. Diskussionen gehören in Pull Requests, wo sie geprüft und
  gelöst werden müssen.
- **Releases → Enable release immutability**: an. Ein veröffentlichtes Release bekommt dann keine neuen oder geänderten
  Assets mehr, und sein Tag lässt sich nicht verschieben. CID veröffentlicht Releases zuerst als Entwurf, funktioniert
  also mit dieser Einstellung.

Details: [Allgemeine Einstellungen](../security/github.md#general-settings).

### Advanced Security {#advanced-security}

Settings → Advanced Security:

- **Private vulnerability reporting**: an
- **Dependency graph**, **Dependabot alerts**: an
- **Secret Protection**: an, danach **Push protection** (erscheint darunter, sobald Secret Protection an ist): an
- **Code scanning**: CID lädt die SARIF-Berichte seiner Scanner hoch; die Check-Run-Fehlerschwellen auf *High or higher*
  (Security) und *Only errors* (Standard) setzen

Details: [Advanced Security](../security/github.md#advanced-security).

### Organisation {#organization}

Gehört das Repository zu einer Organisation: Zwei-Faktor-Authentifizierung oder SSO verlangen, die Basisberechtigung der
Mitglieder auf *Read* setzen, nur fine-grained Tokens mit Ablaufdatum erlauben und keine Release-Secrets als
Organisations-Secrets ablegen. Details: [Organisation](../security/github.md#organization).

## Optionale Actions {#optional-actions}

Die meisten optionalen Actions werden durch ein Secret oder eine Variable eingeschaltet, z. B. `SONAR_TOKEN` für
SonarQube oder `MAVEN_REPO_URL` für die Paket-Veröffentlichung, siehe
[Optionale Actions aktivieren](index.md#enabling-optional-actions). Eine neue Variable wirkt mit dem nächsten App-Lauf.

Statische Sites auf GitHub Pages brauchen die Pages-Quelle **GitHub Actions** und die Tag-Regel `v*` im Environment
`github-pages`, siehe [github-pages-publish](../actions/static-sites.md#github-pages-publish).

## Dein erstes Release {#your-first-release}

Pushe einen Tag `v<major>.<minor>.<patch>`, z. B. `git tag v1.0.0 && git push origin v1.0.0`. Der Release-Workflow baut,
signiert (schlüsselloses Sigstore, ohne Einrichtung) und veröffentlicht die Release-Assets und legt eine GitHub Artifact
Attestation ab. Siehe [Releases](index.md#releases) und [Supply Chain](../supply-chain/index.md).

## Checkliste {#checklist}

| Erledigt | Einstellung | Wo |
| --- | --- | --- |
| ☐ | Actions-Einstellungen | Settings → Actions → General |
| ☐ | CID App installiert, Pull Request gemergt | [github.com/apps/cid-workflow](https://github.com/apps/cid-workflow) |
| ☐ | Branch-Ruleset mit Pflicht-Review und Status-Checks, `CODEOWNERS` | Settings → Rules → Rulesets |
| ☐ | Tag-Rulesets für `v*`: Schutz, Erstellung | Settings → Rules → Rulesets |
| ☐ | Environment `release` mit Tag-Regel `v*` und den Release-Secrets | Settings → Environments |
| ☐ | Keine Release-Secrets auf Repository- / Organisationsebene | Settings → Secrets and variables → Actions |
| ☐ | Commit-Kommentare aus, Release immutability an | Settings → General |
| ☐ | Private vulnerability reporting, Dependabot alerts, Secret Protection, danach Push protection | Settings → Advanced Security |
| ☐ | Fehlerschwellen für Code Scanning | Settings → Advanced Security → Code scanning |

Alle empfohlenen Einstellungen mit Hintergrund: [GitHub-Repository absichern](../security/github.md).
