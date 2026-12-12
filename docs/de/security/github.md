# GitHub-Repository absichern

Empfohlene Repository-Einstellungen für Projekte, die mit CID gebaut werden. Sie legen fest, wer Code und Release-Tags
ändern darf, welche Workflows Secrets lesen können und was GitHub für dich scannt. Nutze dafür durchgehend
**Rulesets**: Sie ersetzen die klassischen Branch-Protection-Regeln und die entfernten Tag-Protection-Regeln, lassen
sich einmal für die ganze Organisation definieren und zeigen in der Oberfläche, wer sie umgangen hat.

Einige Funktionen brauchen in privaten Repositorys einen kostenpflichtigen Plan (Schutzregeln für Environments, GitHub
Secret Protection, GitHub Code Security); in öffentlichen Repositorys sind sie kostenlos.

Um ein neues Repository Schritt für Schritt einzurichten, folge [Erste Schritte auf github.com](../getting-started/github.md).

## Branch-Ruleset {#branch-ruleset}

Settings → Rules → Rulesets → New ruleset → **New branch ruleset**

Oder <a href="/rulesets/github-branch-ruleset.json" download>github-branch-ruleset.json</a> importieren (New ruleset → **Import a ruleset**): alles unten außer Status-Checks, Code Scanning und
signierten Commits, die vom Repository abhängen. Mit nur einem Maintainer kann niemand dessen Pull Requests freigeben:
<a href="/rulesets/github-branch-ruleset-single-maintainer.json" download>github-branch-ruleset-single-maintainer.json</a> erlaubt zusätzlich der Rolle *Admin*, die Regeln nur für Pull Requests zu umgehen, sodass
Merges ohne Freigabe funktionieren und direkte Pushes blockiert bleiben.

- **Target branches**: *Include default branch*, dazu `develop`, falls verwendet.
- **Bypass list**: leer. Soll CID seine Workflow-Pull-Requests [automatisch mergen](../app/index.md#auto-merge), füge die CID
  GitHub App mit *For pull requests only* hinzu.
- Aktivieren:
  - **Restrict deletions** und **Block force pushes**
  - **Require linear history**
  - **Require a pull request before merging**:
    - *Required approvals*: 1 oder mehr, je nach Teamgröße
    - *Dismiss stale pull request approvals when new commits are pushed*
    - *Require review from Code Owners*, mit einem `CODEOWNERS`-Eintrag für `/.github/` und `/.cid/`, damit
      Änderungen an Workflows eine Freigabe der Owner brauchen
    - *Require approval of the most recent reviewable push*
    - *Require conversation resolution before merging*
  - **Require status checks to pass**: die Jobs des CID-Pull-Request-Workflows. CID rendert die Jobs aus den
    erkannten Modulen, passe die Liste also an, wenn Module hinzukommen oder wegfallen.
  - **Require code scanning results** (optional): die Tools, deren SARIF-Berichte CID hochlädt, mit den Schwellen
    unten.
  - **Require signed commits** (optional): nur wenn alle Mitwirkenden und Bots signieren.

## Tag-Rulesets {#tag-rulesets}

Settings → Rules → Rulesets → New ruleset → **New tag ruleset**, zweimal, beide mit **Target tags** `v*` (die
Release-Tags). Die Bypass list gilt für alle Regeln eines Rulesets, die Regeln, die niemand umgehen darf, brauchen also
ein eigenes Ruleset.

| Ruleset | Regeln | Bypass list | Import |
| --- | --- | --- | --- |
| Schutz | **Restrict updates**, **Restrict deletions**, **Block force pushes** | leer | <a href="/rulesets/github-tag-protection-ruleset.json" download>github-tag-protection-ruleset.json</a> |
| Erstellung | **Restrict creations** | die Personen oder das Team, die releasen dürfen, z. B. die Rollen *Maintain* und *Admin* | <a href="/rulesets/github-tag-creation-ruleset.json" download>github-tag-creation-ruleset.json</a> |

Eine Datei importierst du mit New ruleset → **Import a ruleset**. Release-Tags lassen sich dann nicht mehr verschieben
oder löschen, auch nicht von Admins (außer durch Abschalten des Rulesets); ein fehlerhaftes Release behebst du mit einer
neuen Version.

Ein gepushter `v*`-Tag startet den Release-Workflow. Ohne diese Rulesets kann jeder mit Schreibrechten ein Release
auslösen und die Tag-Regel des Environments `release` erfüllen.

## Environments {#environments}

Lege Release- und Deployment-Secrets im Environment `release` und in Deployment-Environments ab statt als Repository-
oder Organisations-Secrets, damit ein auf einem Branch gepushter Workflow sie nicht lesen kann. Einrichtung:
[Geschützte Environments](environments.md#github).

## Allgemeine Einstellungen {#general-settings}

Settings → General

| Abschnitt | Einstellung | Wert |
| --- | --- | --- |
| Commits | Allow comments on individual commits | aus |
| Releases | Enable release immutability | an |

- **Commit-Kommentare** liegen außerhalb von Pull Requests und Reviews: Sie gehen leicht unter, lassen sich nicht als
  zu lösen erzwingen und sind ein häufiger Spam-Kanal. Diskussionen gehören in Pull Requests und Issues.
- **Release immutability**: Ein veröffentlichtes Release bekommt keine neuen oder geänderten Assets mehr, und sein Tag
  kann weder verschoben noch gelöscht werden. CID legt Releases zuerst als Entwurf an und veröffentlicht sie erst, wenn
  alle Assets hochgeladen sind, funktioniert also mit unveränderlichen Releases.

## Actions-Einstellungen {#actions-settings}

Settings → Actions → General

| Einstellung | Wert |
| --- | --- |
| Actions permissions | *Allow selected actions and reusable workflows*: von GitHub erstellte Actions und `step-security/harden-runner@*` (die Actions der CID-Workflows) |
| Require actions to be pinned to a full-length commit SHA | an: CID pinnt jede Action per Commit-Hash |
| Fork pull request workflows | *Require approval for all external contributors* |
| Workflow permissions | *Read repository contents and packages permissions*: CID vergibt Schreibrechte pro Job |
| Allow GitHub Actions to create and approve pull requests | aus |

Die Pflicht zum SHA-Pinning ist eine Checkbox unter den erlaubten Actions. Damit lehnt GitHub jedes `uses:` ab, das
auf einen Tag oder Branch verweist: Ein Tag lässt sich jederzeit auf Schadcode umbiegen (wie bei der Kompromittierung von
`tj-actions/changed-files`), ein Commit-SHA nicht. Das gilt auch für von Hand geschriebene Workflows neben denen von CID.

Setze diese Werte in den Organisationseinstellungen, damit sie für alle Repositorys gelten.

## Advanced Security {#advanced-security}

Settings → Advanced Security

- **Private vulnerability reporting**: an, damit Meldungen als Entwurf eines Security Advisory ankommen statt als
  öffentliches Issue.
- **Dependency graph** und **Dependabot alerts**: an.
- **Secret Protection**: zuerst aktivieren; es überwacht das Repository laufend auf offengelegte Secrets. Danach
  darunter **Push protection** aktivieren, das Pushes mit unterstützten Secret-Typen blockiert. Validity checks
  aktivieren, wo verfügbar.
- **Code scanning**: CID lädt die SARIF-Berichte seiner Scanner hoch. Unter *Protection rules → Check runs failure
  threshold* die *Security alert severity* auf *High or higher* (oder *Medium or higher*) und die *Standard alert
  severity* auf *Only errors* setzen.

## Dependency-Updates {#dependency-updates}

Nutze [Renovate](https://docs.renovatebot.com/) oder Dependabot Version Updates für die Abhängigkeiten des Projekts.
Die erzeugten CID-Workflows und ihre gepinnten Actions aktualisiert die CID App, nicht diese Tools.

## Organisation {#organization}

- Zwei-Faktor-Authentifizierung oder SSO mit deinem Identity Provider verlangen.
- Die Basisberechtigung für Mitglieder auf *Read* setzen und Schreibrechte über Teams vergeben.
- Nur fine-grained Personal Access Tokens mit Ablaufdatum erlauben und ihre Freigabe verlangen.
- Die Rulesets und Actions-Einstellungen oben einmal auf Organisationsebene für alle Repositorys definieren.
- Keine Organisations-Secrets für Release- und Deployment-Zugangsdaten verwenden. Environments gibt es nur pro
  Repository, ein Organisations-Secret lässt sich also an keines binden: jeder Workflow jedes ausgewählten Repositorys
  liest es auf jedem Branch, ohne Deployment-Branch-Regeln und Required Reviewers. Lege sie als Environment-Secrets in
  jedem Repository an, siehe [Geschützte Environments](environments.md#github).
