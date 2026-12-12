# Secret Management

Actions get secrets (tokens, passwords, signing keys, kubeconfigs) as environment variables. This page covers where
they can come from and how to store them encoded or encrypted. How CID keeps them out of logs is described in
[Log redaction](redaction.md).

## Sources

| Source | Use for | Notes |
| --- | --- | --- |
| CI/CD variables | most secrets | GitHub: repository / organization / environment **secrets**; GitLab: masked, protected project / group variables |
| `cid.yml` `env:` | values committed to the repository | only with [encryption](#encoded-and-encrypted-values) for secrets |
| `.env` in the working directory | local runs | ignored by App renders |
| Deployment files (`.env-common`, `.env-<environment>`) | settings and secrets of a [deployment](../actions/helm.md#deployment-modules) | committed next to the deployment, encrypt secrets |

Precedence (highest first): process environment (CI/CD variables), `.env`, `cid.yml`. For deployments, CI/CD variables
take precedence over the deployment files. See
[Project configuration](../configuration/project-config.md#environment-priority).

An action only receives the variables it declares; declared secrets are passed to generated GitHub jobs from
`secrets.*`. See [Environment variables](../configuration/environment-variables.md#action-environment). Keep release and
deployment secrets in environments, not at repository level: see [Protected environments](environments.md).

## Encoded and encrypted values

Any value from the sources above can be wrapped:

| Value | Result |
| --- | --- |
| `ENC[base64:<data>]` | base64 decoded: for values with newlines or special characters, **not** a protection |
| `ENC[pgp:<message>]` | decrypted with an OpenPGP key; `<message>` is an ASCII-armored PGP message or its base64 encoding |

Decoded values are always [redacted](redaction.md) from logs. A deployment file value that can't be decoded fails the
step.

### Encrypting with OpenPGP

The private key is provided to the CI job; the encrypted values can be committed:

| Variable | Description |
| --- | --- |
| `CID_SECRET_PGP_PRIVATE_KEY` | ASCII-armored private key (secret CI/CD variable) |
| `CID_SECRET_PGP_PRIVATE_KEY_PASSWORD` | its passphrase, if any (secret CI/CD variable) |

Without `CID_SECRET_PGP_PRIVATE_KEY`, `ENC[pgp:...]` values are passed on unchanged.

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

Anyone with the public key can add or rotate values; only the CI job can read them.

Secret CI/CD variables are visible to [rules](../concepts/rules.md#plan-time-vs-runtime) only as `***`: whether a
secret is set can enable an action, its value never enters the plan or the generated CI files. Release signing keys
(`GPG_PRIVATE_KEY`, `MAVEN_GPG_SIGN_*`) are ordinary secret variables, see [Signing](../supply-chain/signing.md).
