# Erste Schritte auf gitlab.com

Diese Anleitung richtet ein Projekt auf gitlab.com mit der verwalteten CID App ein, vom Hinzufügen der App bis zum
ersten Release, einschließlich der empfohlenen Sicherheitseinstellungen. Jeder Schritt verweist auf die Referenzseite
mit den Details. Was CID ausführt und wie du es konfigurierst, steht in der [Übersicht](index.md). Mit *Premium* oder
*Ultimate* markierte Funktionen brauchen diesen Tarif.

## CID-Bot-Benutzer hinzufügen {#add-the-cid-bot-user}

GitLab hat keine installierbaren Apps, daher arbeitet die verwaltete App über einen Bot-Benutzer. Füge
[`cidverse-app`](https://gitlab.com/cidverse-app) als Mitglied mit der Rolle **Maintainer** hinzu: in einem einzelnen
Projekt (**Manage → Members → Invite members**) oder in einer Gruppe, was alle Projekte darin abdeckt.

Developer-Zugriff reicht nicht: CID liest die CI/CD-Variablen des Projekts (sie entscheiden, welche Actions geplant
werden), was GitLab nur Maintainern erlaubt, und listet nur Projekte auf, in denen es Maintainer ist.

Zum Beenden entfernst du das Mitglied; die erzeugten Dateien bleiben, bis du sie löschst.

## Merge Request prüfen und mergen {#review-and-merge-the-merge-request}

CID öffnet einen Merge Request vom Branch `ci/cid-workflow-<cid-version>` mit `.gitlab-ci.yml`,
`.cid/state-gitlab.json` und `.cid/scripts/install.sh`. Prüfe ihn wie jede andere Änderung: Die State-Datei listet
jeden Step mit seinen Tools, Variablen, Netzwerkzugriffen und Berechtigungen. Dann merge ihn.

Spätere CID-Versionen und Repository-Änderungen kommen als neue oder aktualisierte Merge Requests, siehe
[Der Pull / Merge Request von CID](index.md#the-cid-pull--merge-request).

## Projekt absichern {#secure-the-project}

Release-Secrets und das Recht, ein Release zu veröffentlichen, sind das Ziel eines Angreifers. Die folgenden
Einstellungen stellen sicher, dass nur geprüfter Code auf den Default-Branch kommt, nur Release-Verantwortliche ein
Release starten und nur Release-Jobs die Release-Secrets lesen. Die meisten gibt es auch auf Gruppenebene: Setze sie
dort, damit sie für jedes Projekt gelten.

### Geschützte Branches {#protected-branches}

Settings → Repository → Protected branches, für den Default-Branch (und `develop`, falls verwendet):

- *Allowed to merge*: Maintainers
- *Allowed to push and merge*: No one
- *Allowed to force push*: aus
- *Code owner approval* (*Premium*): an, mit einem `CODEOWNERS`-Eintrag für `/.gitlab-ci.yml` und `/.cid/`

Details: [Geschützte Branches](../security/gitlab.md#protected-branches).

### Geschützte Tags {#protected-tags}

Settings → Repository → Protected tags: Tag `v*`, *Allowed to create*: Maintainers (oder eine Release-Gruppe).

Ein gepushter `v*`-Tag startet die Release-Pipeline. Geschützte Variablen werden nur an Pipelines geschützter Branches
und Tags übergeben, das hält die Release-Secrets von anderen Refs fern. Details:
[Geschützte Tags](../security/gitlab.md#protected-tags).

### Merge Requests {#merge-requests}

Settings → Merge requests:

- **Merge method**: *Fast-forward merge*
- **Merge checks**: *Pipelines must succeed* (mit *Skipped pipelines are considered successful* aus) und *All threads
  must be resolved*
- **Approvals** (*Premium*): eine Regel mit mindestens einer Freigabe, *Prevent approval by merge request creator*,
  *Prevent approvals by users who add commits* und *Remove all approvals*, wenn ein Commit hinzukommt

Details: [Merge Requests](../security/gitlab.md#merge-requests).

### Release-Environment und Variablen {#release-environment-and-variables}

1. Operate → Environments → **New environment** `release`. CID bindet Release-Jobs nur an Environments, die existieren,
   lege es also vor dem nächsten Rendern an.
2. Settings → CI/CD → Variables: die Release-Secrets anlegen, z. B. `GPG_PRIVATE_KEY`, `GPG_PASSPHRASE`, `MAVEN_*`,
   Registry- und Publishing-Tokens, mit Environment-Scope `release`, *Protect variable* und *Masked and hidden*.
3. *Protected environments* (*Premium*): Settings → CI/CD → Protected environments: `release`, *Allowed to deploy*:
   Maintainers oder eine Release-Gruppe, optional mit Pflicht-Freigaben.

Lege die Environments `main` / `nightly` genauso an, falls Main- oder Nightly-Steps Secrets brauchen (z. B. Snapshot-Publishing), und schütze jedes
Deployment-Environment (`staging`, `production`, ...) vor seinem ersten Deployment. Lege Release-Secrets nicht als
Gruppenvariablen ab: Jedes Projekt der Gruppe bekommt sie. Secrets, die die Main- oder Merge-Request-Pipelines brauchen,
z. B. `SONAR_TOKEN`, bleiben ohne Scope. Details: [Geschützte Environments](../security/environments.md#gitlab).

### CI/CD-Einstellungen {#cicd-settings}

Settings → CI/CD:

| Einstellung | Wert |
| --- | --- |
| Variables → *Minimum role to use pipeline variables* | *No one allowed*, damit niemand beim Starten einer Pipeline Variablen (z. B. `CID_EGRESS_FILTER`) überschreibt |
| Job token permissions | *Limit access to this project* |
| Runners | mit eigenen Runnern: Release- und Deploy-Jobs auf *protected* Runnern ausführen, ausgewählt über `CID_RUNNER_TAGS_<STAGE>` |

Details: [CI/CD-Einstellungen](../security/gitlab.md#cicd-settings).

### Push-Regeln und Secret-Erkennung {#push-rules-and-secret-detection}

- Settings → Repository → Push rules (*Premium*): *Prevent pushing secret files*, *Reject unverified users*
- Secure → Security configuration → **Secret push protection** (*Ultimate*)
- Eine `SECURITY.md` hinzufügen, die um ein vertrauliches Issue oder eine E-Mail statt eines öffentlichen Issues bittet

Details: [Push-Regeln](../security/gitlab.md#push-rules-premium), [Sicherheits-Scans](../security/gitlab.md#security-scanning).

### Gruppe {#group}

Zwei-Faktor-Authentifizierung oder SAML SSO verlangen, Zugriff über Gruppenmitgliedschaft mit der niedrigsten
ausreichenden Rolle vergeben und Projekt- oder Gruppen-Access-Tokens mit Ablaufdatum bevorzugen. Details:
[Gruppe und Instanz](../security/gitlab.md#group-and-instance).

## Optionale Actions {#optional-actions}

Die meisten optionalen Actions werden durch eine CI/CD-Variable eingeschaltet, z. B. `SONAR_TOKEN` für SonarQube oder
`MAVEN_REPO_URL` für die Paket-Veröffentlichung, siehe [Optionale Actions aktivieren](index.md#enabling-optional-actions).
Eine neue Variable wirkt mit dem nächsten App-Lauf. Statische Sites werden ohne weitere Einrichtung auf GitLab Pages
veröffentlicht, siehe [gitlab-pages-publish](../actions/static-sites.md#gitlab-pages-publish).

## Dein erstes Release {#your-first-release}

Pushe einen Tag `v<major>.<minor>.<patch>`, z. B. `git tag v1.0.0 && git push origin v1.0.0`. Die Release-Pipeline
baut, signiert (schlüsselloses Sigstore, ohne Einrichtung) und veröffentlicht die Release-Assets in einem GitLab-Release.
Siehe [Releases](index.md#releases) und [Supply Chain](../supply-chain/index.md).

## Checkliste {#checklist}

| Erledigt | Einstellung | Wo |
| --- | --- | --- |
| ☐ | `cidverse-app` als Maintainer hinzugefügt, Merge Request gemergt | Manage → Members |
| ☐ | Default-Branch geschützt, Code-Owner-Freigabe, `CODEOWNERS` | Settings → Repository → Protected branches |
| ☐ | Geschützte Tags `v*` | Settings → Repository → Protected tags |
| ☐ | Fast-forward merge, Pipelines must succeed, Freigaben | Settings → Merge requests |
| ☐ | Environment `release` | Operate → Environments |
| ☐ | Release-Secrets protected, masked and hidden, mit Scope `release` | Settings → CI/CD → Variables |
| ☐ | Protected environments (*Premium*) | Settings → CI/CD → Protected environments |
| ☐ | Pipeline-Variablen: No one allowed, Job-Token eingeschränkt | Settings → CI/CD |
| ☐ | Push-Regeln (*Premium*), Secret push protection (*Ultimate*) | Settings → Repository, Secure |

Alle empfohlenen Einstellungen mit Hintergrund: [GitLab-Projekt absichern](../security/gitlab.md).
