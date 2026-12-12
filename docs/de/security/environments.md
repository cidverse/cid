# Geschützte Environments

Repository- und Organisations-Secrets auf GitHub sowie ungeschützte CI/CD-Variablen auf GitLab kann jede Pipeline des
Repositorys lesen. Wer einen Branch pushen kann, auch ein kompromittiertes Konto oder ein geleaktes Token, kann einen
Workflow hinzufügen, der sie ausgibt. Lege Release- und Deployment-Secrets deshalb in **Environments** ab. Nur Jobs,
die an das Environment gebunden sind, bekommen sie, und das Environment legt fest, welche Refs und Personen diese Jobs
ausführen dürfen.

## Von CID verwendete Environments {#environments-used-by-cid}

| Steps | Environment |
| --- | --- |
| Release-Workflow (Tags) | `release` |
| Main-Workflow (Default-Branch) | `main` |
| Nightly-Workflow | `nightly` |
| Pull-Request-Workflow | keins |
| `deploy`-Steps eines [Deployment-Moduls](../actions/helm.md#deployment-modules) | das Deployment-Environment des Moduls, gleicher Name |
| `github-pages-publish` | `github-pages` |

- Die Workflow-Environments heißen wie der Workflow-Typ: `main` wird unabhängig vom Namen des Default-Branches verwendet.
- Ein Main-, Release- oder Nightly-Step läuft nur dann in `main` / `release` / `nightly`, wenn er eine Variable
  deklariert, die in diesem Environment definiert ist, z. B. `sign-artifacts`, sobald `GPG_PRIVATE_KEY` ein
  Environment-Secret ist, oder `gradle-publish`, sobald `MAVEN_REPO_SNAPSHOT_PASSWORD` ein Secret von `main` ist. Andere
  Steps (Build, Test, Lint) nicht: Sie brauchen keine Freigabe und sehen seine Secrets nie.
- [Regeln](../concepts/rules.md#environments) sehen die Variablen dieser Environments (Secrets als `***`). Wird ein
  Secret aus dem Repository nach `release` verschoben, bleibt die Action aktiv.
- `main`, `release` und `nightly` werden nur verwendet, wenn sie existieren. Sonst würden GitHub und GitLab sie bei der ersten
  Verwendung ohne Schutz anlegen. Lege das Environment zuerst an und rendere die Pipeline danach neu.
- Deployment-Environments werden immer mit dem Namen des Moduls verwendet. Lege sie vor dem ersten Deployment an und
  schütze sie.
- Regeln, die nur mit den Variablen eines Environments passen, erzeugen weiterhin einen Step pro passendem Environment
  (`release-.*`, `pr-.*`, `nightly-.*`), siehe [Regeln: Environments](../concepts/rules.md#environments).

## GitHub {#github}

1. **Environments anlegen**: Settings → Environments → New environment: `release`, bei Bedarf `main` / `nightly` und
   jedes Deployment-Environment (`dev`, `staging`, `production`, ...).
2. **Deployment branches and tags**: *Selected branches and tags* wählen. `release`: Tag-Regel `v*`. `main` / `nightly`:
   der Default-Branch (und `develop`, falls vorhanden). Deployment-Environments: die Refs, die sie deployen, meist die Tag-Regel `v*`.
3. **Required reviewers** (optional): Personen oder Teams eintragen und *Prevent self-review* aktivieren. Mindestens
   für Produktions-Deployments empfohlen.
4. **Secrets verschieben**: Release-Secrets (`GPG_PRIVATE_KEY`, `MAVEN_*`, Registry- und Publishing-Tokens) und
   Deployment-Secrets (`KUBECONFIG_*`) als Environment-Secrets anlegen. Danach **die Kopien im Repository / in der
   Organisation löschen**: Ein Environment-Secret gewinnt nur innerhalb des Environments, die Repository-Kopie bleibt
   überall lesbar.
5. **Release-Tags schützen**: Settings → Rules → Rulesets → New tag ruleset für `v*`. Creations, Updates und Deletions
   einschränken und nur Release-Verantwortliche in die Bypass-Liste aufnehmen. Ohne das kann jeder mit Schreibrechten
   einen `v*`-Tag pushen und die Tag-Regel des Environments erfüllen. Weitere Repository-Einstellungen:
   [GitHub-Repository absichern](github.md).

Environments, Environment-Secrets und Branch- / Tag-Regeln in privaten Repositorys brauchen GitHub Pro, Team oder
Enterprise. Required reviewers in privaten Repositorys brauchen GitHub Enterprise.

## GitLab {#gitlab}

1. **Environments anlegen**: Operate → Environments → New environment: `release`, bei Bedarf `main` / `nightly`. GitLab listet
   nur existierende Environments, CID bindet Jobs also erst nach dem Anlegen daran. Deployment-Environments entstehen
   beim ersten Deployment, schütze sie aber vorher (Schritt 4).
2. **Variablen einschränken**: Settings → CI/CD → Variables: Environment-Scope `release` (bzw. das
   Deployment-Environment) setzen und *Protect variable* sowie *Masked* (oder *Masked and hidden*) aktivieren.
3. **Release-Tags schützen**: Settings → Repository → Protected tags: `v*`, *Allowed to create*: Maintainers.
   Geschützte Variablen bekommen nur Pipelines geschützter Branches und Tags.
4. **Protected environments** (Premium): Settings → CI/CD → Protected environments: `release` und
   Produktions-Deployment-Environments, *Allowed to deploy*: Maintainers oder eine Release-Gruppe, optional mit
   Pflicht-Freigaben.

Jeder an ein Environment gebundene Job erzeugt dort ein Deployment, das Environment listet also jedes Release. Weitere
Projekteinstellungen: [GitLab-Projekt absichern](gitlab.md).

## Was im Repository bleibt {#what-stays-in-the-repository}

Secrets, die der Pull-Request-Workflow braucht, z. B. `SONAR_TOKEN`, können nicht in einem Environment liegen: Dieser
Workflow verwendet keins. Lass sie auf Repository-Ebene, mit einem Token mit möglichst wenigen Rechten. Secrets, die nur
der Main-Workflow braucht, z. B. Zugangsdaten für Snapshot-Publishing, können nach `main` verschoben werden.
