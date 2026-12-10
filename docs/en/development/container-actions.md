# Container Actions and the REST API

Container actions (`type: container`) run in an image and use CID's REST API for everything that needs the CID context:
environment, modules, files, commands, VCS data and artifacts. They come from [catalogs](../cli/index.md#catalog).

## Catalog definition

```yaml
actions:
  - repository: my-catalog
    uri: my-catalog/my-action
    type: container
    version: 1.0.0
    container:
      image: ghcr.io/example/my-action:1.0.0
      digest: sha256:...          # filled by `cid catalog process`, execution is pinned to it
      command: /my-action
    metadata:
      name: my-action
      description: Does something useful.
      category: sast
      scope: project              # or module
      rules:
        - expression: NCI_COMMIT_REF_TYPE == "branch"
      access:
        env:
          - name: MY_TOKEN
            secret: true
        network:
          - host: api.example.com:443
      output:
        artifacts:
          - type: report
            format: sarif
```

The metadata has the same fields as builtin actions (see [Pipeline model](../concepts/pipeline-model.md#actions)).

## Runtime

The container executor:

- starts the API for the step on a **unix socket**, mounted at `/cid/socket/cid.socket` (`CID_API_SOCKET`); on Windows
  hosts it uses an HTTP port instead (`CID_API_ADDR`, e.g. `http://host.docker.internal:<port>`),
- protects the API with a per-run secret, passed as `CID_API_SECRET` (send `Authorization: Bearer <secret>`),
- mounts the project directory and temp directory, CA certificates and, under the egress filter, the inspection CA,
- sets the mirror environment of the step (`GOPROXY`, `NPM_CONFIG_REGISTRY`, ...),
- records the image digest in the step's audit log.

## Endpoints

The API is specified in `pkg/core/restapi/openapi.yaml`.

| Endpoint | Method | Purpose |
| --- | --- | --- |
| `/v1/health` | GET | health check |
| `/v1/log` | POST | log a message |
| `/v1/job/project-action-data` | GET | full context of a project-scoped action |
| `/v1/job/module-action-data` | GET | full context of a module-scoped action |
| `/v1/job/config` | GET | action config |
| `/v1/job/env` | GET | environment (`NCI_*` + declared variables) |
| `/v1/job/module` | GET | current module (module scope only) |
| `/v1/job/deployment` | GET | deployment details for deployment jobs |
| `/v1/repoanalyzer/module` | GET | all modules |
| `/v1/vcs/commit`, `/v1/vcs/commit/{id}` | GET | commits |
| `/v1/vcs/tag`, `/v1/vcs/release` | GET | tags, releases |
| `/v1/vcs/diff` | GET | diff between two references |
| `/files/list`, `/files/read` | GET | list / read files |
| `/files/write` | POST | write a file |
| `/artifact` | GET / POST | list / upload artifacts |
| `/artifact/download` | GET | download an artifact |
| `/v1/command/execute` | POST | run a command with CID's executable selection |

## Developing locally

```bash
cid api --type socket --socket cid.socket --secret dev
cid api --type http --listen localhost:7400 --secret dev
```

serves the same API for the current repository, so an action can be developed outside a pipeline.
