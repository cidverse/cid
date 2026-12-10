# Ansible

Applies to modules with `MODULE_BUILD_SYSTEM == "ansible"`. Role requirements in `<roles dir>/requirements.yml` are
installed with `ansible-galaxy install` first.

## ansible-lint

| | |
| --- | --- |
| Stage | lint |
| Tools | `ansible-lint`, `ansible-galaxy` |
| Output | `report`: `sarif` |

Runs `ansible-lint --project . --profile production --sarif-file ...`.

| Config | Default |
| --- | --- |
| `ANSIBLE_LINT_PROFILE` | `production` |
| `ANSIBLE_GALAXY_ROLES_DIR` | `roles` |

## ansible-deploy

| | |
| --- | --- |
| Stage | deploy (release) |
| Tools | `ansible-playbook`, `ansible-galaxy` |

Runs `ansible-playbook <playbook> -i <inventory>`.

| Variable | Default |
| --- | --- |
| `ANSIBLE_PLAYBOOK` | `playbook.yml` in the module |
| `ANSIBLE_INVENTORY` | `inventory` in the module |
| `ANSIBLE_GALAXY_ROLES_DIR` | `roles` |
