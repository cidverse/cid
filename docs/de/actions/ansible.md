# Ansible

Gilt für Module mit `MODULE_BUILD_SYSTEM == "ansible"`. Rollen-Abhängigkeiten in `<roles dir>/requirements.yml` werden
zuerst mit `ansible-galaxy install` installiert.

## ansible-lint {#ansible-lint}

| | |
| --- | --- |
| Stage | lint |
| Tools | `ansible-lint`, `ansible-galaxy` |
| Output | `report`: `sarif` |

Führt `ansible-lint --project . --profile production --sarif-file ...` aus.

| Konfiguration | Standard |
| --- | --- |
| `ANSIBLE_LINT_PROFILE` | `production` |
| `ANSIBLE_GALAXY_ROLES_DIR` | `roles` |

## ansible-deploy {#ansible-deploy}

| | |
| --- | --- |
| Stage | deploy (release) |
| Tools | `ansible-playbook`, `ansible-galaxy` |

Führt `ansible-playbook <playbook> -i <inventory>` aus.

| Variable | Standard |
| --- | --- |
| `ANSIBLE_PLAYBOOK` | `playbook.yml` im Modul |
| `ANSIBLE_INVENTORY` | `inventory` im Modul |
| `ANSIBLE_GALAXY_ROLES_DIR` | `roles` |
