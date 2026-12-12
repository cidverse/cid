# GitLab-Projekt absichern

Empfohlene Projekteinstellungen für Projekte, die mit CID gebaut werden. Sie legen fest, wer Code und Release-Tags
ändern darf, welche Jobs Secrets lesen können und was GitLab vor einem Merge prüft. Mit *Premium* oder *Ultimate*
markierte Funktionen brauchen diesen Tarif. Die meisten Einstellungen gibt es auch auf Gruppenebene: Setze sie dort,
damit sie für alle Projekte gelten.

Um ein neues Projekt Schritt für Schritt einzurichten, folge [Erste Schritte auf gitlab.com](../getting-started/gitlab.md).

## Geschützte Branches {#protected-branches}

Settings → Repository → Protected branches

| Branch | Allowed to merge | Allowed to push and merge | Allowed to force push | Code-Owner-Freigabe |
| --- | --- | --- | --- | --- |
| Default-Branch (`main`) | Maintainers | No one | aus | an (*Premium*) |
| `develop`, falls verwendet | Maintainers (oder Developers + Maintainers) | No one | aus | an (*Premium*) |

Mit Code-Owner-Freigabe einen `CODEOWNERS`-Eintrag für `/.gitlab-ci.yml` und `/.cid/` anlegen, damit Änderungen an
der Pipeline eine Freigabe der Owner brauchen.

## Geschützte Tags {#protected-tags}

Settings → Repository → Protected tags

Tag `v*`, *Allowed to create*: Maintainers (oder eine Release-Gruppe).

Ein gepushter `v*`-Tag startet die Release-Pipeline. Geschützte Tags können Benutzer ohne Berechtigung nicht löschen,
und [geschützte Variablen](environments.md#gitlab) bekommen nur Pipelines geschützter Branches und Tags. Das hält die
Release-Secrets von anderen Refs fern.

## Merge Requests {#merge-requests}

Settings → Merge requests

- **Merge method**: *Fast-forward merge*.
- **Squash commits when merging**: *Require* (oder *Encourage*).
- **Merge checks**:
  - *Pipelines must succeed*, mit *Skipped pipelines are considered successful* aus
  - *All threads must be resolved*

### Freigaben (Premium) {#approvals-premium}

Settings → Merge requests → Merge request approvals

- Eine Approval-Regel mit 1 oder mehr erforderlichen Freigaben, je nach Teamgröße.
- Approval settings:
  - *Prevent approval by merge request creator*
  - *Prevent approvals by users who add commits*
  - *Prevent editing approval rules in merge requests*
  - *When a commit is added*: *Remove all approvals*

## Push-Regeln (Premium) {#push-rules-premium}

Settings → Repository → Push rules

- *Prevent pushing secret files*
- *Reject unverified users*
- *Reject unsigned commits* (optional): nur wenn alle Mitwirkenden und Bots signieren.

## CI/CD-Einstellungen {#cicd-settings}

Settings → CI/CD

| Einstellung | Wert |
| --- | --- |
| Variables | Release- und Deployment-Secrets *Protected*, *Masked and hidden* und auf ihr Environment eingeschränkt, siehe [Geschützte Environments](environments.md#gitlab) |
| Variables → *Minimum role to use pipeline variables* | *No one allowed*: Niemand kann beim Starten einer Pipeline Variablen überschreiben (z. B. `CID_EGRESS_FILTER`) |
| Job token permissions | *Limit access to this project*, nur Projekte in der Allowlist, die wirklich Zugriff brauchen |
| Runners | Release- und Deploy-Jobs auf *geschützten* Runnern ausführen (nur Jobs geschützter Branches und Tags), ausgewählt über `CID_RUNNER_TAGS_<STAGE>`, siehe [Runner-Tags](../app/server-gitlab.md#runner-tags) |
| Protected environments (*Premium*) | `release` und Produktions-Deployment-Environments, siehe [Geschützte Environments](environments.md#gitlab) |

Merge Requests aus Forks führen ihre Pipelines im Fork aus, ohne die Variablen des Hauptprojekts. Führe sie erst nach
einer Prüfung der Änderungen im Hauptprojekt aus.

## Sicherheits-Scans {#security-scanning}

- Die Secret-, Abhängigkeits- und Code-Scanner von CID laufen in der Pipeline. GitLab zeigt ihre Ergebnisse als
  Code-Quality-Berichte im Merge Request.
- **Secret push protection** (*Ultimate*): Secure → Security configuration. Blockiert Pushes mit bekannten
  Secret-Typen.
- **Meldung von Schwachstellen**: GitLab hat kein privates Meldeformular. Lege eine `SECURITY.md` an, die um ein
  vertrauliches Issue oder eine E-Mail statt eines öffentlichen Issues bittet.

## Dependency-Updates {#dependency-updates}

Nutze [Renovate](https://docs.renovatebot.com/) für die Abhängigkeiten des Projekts. Die erzeugte `.gitlab-ci.yml`
aktualisiert die CID App, nicht Renovate.

## Gruppe und Instanz {#group-and-instance}

- Zwei-Faktor-Authentifizierung für die Gruppe verlangen (Settings → General → Permissions) oder SAML-SSO (*Premium*).
- Zugriff über Gruppenmitgliedschaft vergeben, mit der niedrigsten ausreichenden Rolle.
- Projekt- oder Gruppen-Access-Tokens mit Ablaufdatum statt Personal Access Tokens verwenden.
- Geschützte Branches, Approval-Regeln und Push-Regeln auf Gruppenebene definieren, damit neue Projekte sie bekommen.
- Keine Gruppenvariablen für Release- und Deployment-Secrets verwenden. Jedes Projekt der Gruppe und ihrer Untergruppen
  bekommt sie, Environment-Scopes für Gruppenvariablen brauchen *Premium*, und geschützte Environments werden pro Projekt
  eingerichtet: ein Maintainer irgendeines Projekts der Gruppe kann ein ungeschütztes `release`-Environment anlegen und
  das Secret lesen. Lege sie als geschützte, auf das Environment beschränkte Projektvariablen an, siehe
  [Geschützte Environments](environments.md#gitlab).
