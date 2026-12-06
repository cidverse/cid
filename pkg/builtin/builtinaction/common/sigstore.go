package common

import (
	"net/url"
	"strings"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/sigstore"
)

// SigstoreSignEnv opts out of keyless Sigstore signing (`false`), shared by every action that signs with Sigstore.
const SigstoreSignEnv = "CID_SIGSTORE_SIGN"

// SigstoreJavaIDTokenEnv is the environment variable sigstore-java (maven / gradle plugins) reads an OIDC token from.
const SigstoreJavaIDTokenEnv = "SIGSTORE_JAVA_ID_TOKEN"

// NetworkSigstore is the network access of keyless signing against the Sigstore public-good instance.
var NetworkSigstore = []actionsdk.ActionAccessNetwork{
	{Host: "*.actions.githubusercontent.com:443"}, // github oidc token endpoint (host varies per runner)
	{Host: "tuf-repo-cdn.sigstore.dev:443"},       // trusted root / signing config
	{Host: "fulcio.sigstore.dev:443"},             // signing certificate
	{Host: "rekor.sigstore.dev:443"},              // transparency log (v1)
	{Host: "*.rekor.sigstore.dev:443"},            // transparency log (v2 shards)
	{Host: "timestamp.sigstore.dev:443"},          // timestamp authority
}

// SigstoreIDTokenAccessEnv is the runner-provided environment a job needs for a Sigstore OIDC token (GitHub Actions:
// token request credentials, GitLab CI: job id_tokens). Declared as patterns so the github workflow template doesn't
// override the runner values.
var SigstoreIDTokenAccessEnv = []actionsdk.ActionAccessEnv{
	{
		Name:        "^ACTIONS_ID_TOKEN_REQUEST_URL$",
		Description: "GitHub Actions OIDC token endpoint (runner-provided with id-token: write).",
		Pattern:     true,
	},
	{
		Name:        "^ACTIONS_ID_TOKEN_REQUEST_TOKEN$",
		Description: "GitHub Actions OIDC token request credential (runner-provided with id-token: write).",
		Pattern:     true,
		Secret:      true,
	},
	{
		Name:        "^" + sigstore.IDTokenEnv + "$",
		Description: "GitLab CI OIDC ID token for the sigstore audience (job id_tokens).",
		Pattern:     true,
		Secret:      true,
	},
}

// SigstoreIDTokens are the job ID tokens keyless signing needs (rendered as GitLab job id_tokens).
var SigstoreIDTokens = []actionsdk.ActionAccessIDToken{
	{Name: sigstore.IDTokenEnv, Audience: sigstore.Audience},
}

// SigstoreKeylessSupported reports whether keyless signing with the public-good instance is possible and not opted
// out: public Fulcio only trusts the OIDC issuers of github.com and gitlab.com, not self-hosted instances.
func SigstoreKeylessSupported(env map[string]string) bool {
	if env[SigstoreSignEnv] == "false" {
		return false
	}
	host := remoteHost(env["NCI_REPOSITORY_REMOTE"])
	return host == "github.com" || host == "gitlab.com"
}

// remoteHost returns the host of a git remote: GitLab CI jobs use a remote with credentials
// (`https://gitlab-ci-token:<token>@gitlab.com/...`), scp-like ssh remotes are `git@github.com:org/repo.git`.
func remoteHost(remote string) string {
	if u, err := url.Parse(remote); err == nil && u.Host != "" {
		return strings.ToLower(u.Hostname())
	}
	if _, rest, ok := strings.Cut(remote, "@"); ok {
		host, _, _ := strings.Cut(rest, ":")
		return strings.ToLower(host)
	}
	return ""
}

// SigstoreJavaEnv returns the environment sigstore-java needs to find the job's OIDC identity. GitLab's job ID token is
// passed as SIGSTORE_JAVA_ID_TOKEN. On GitHub Actions sigstore-java requests the token itself (GITHUB_ACTIONS +
// ACTIONS_ID_TOKEN_REQUEST_*), right before signing: the token is short-lived and a build can run for a while.
func SigstoreJavaEnv(env map[string]string) map[string]string {
	result := make(map[string]string)
	if token := env[sigstore.IDTokenEnv]; token != "" {
		result[SigstoreJavaIDTokenEnv] = token
	} else if env["ACTIONS_ID_TOKEN_REQUEST_URL"] != "" && env["ACTIONS_ID_TOKEN_REQUEST_TOKEN"] != "" {
		result["GITHUB_ACTIONS"] = "true"
	}
	return result
}

// SigstoreSignRelease reports whether a publish action signs keyless with Sigstore: release (tag) builds on github.com /
// gitlab.com unless opted out with CID_SIGSTORE_SIGN=false. Snapshots are not signed, every signature is a permanent
// entry in the public Rekor transparency log.
func SigstoreSignRelease(env map[string]string) bool {
	return env["NCI_COMMIT_REF_TYPE"] == "tag" && SigstoreKeylessSupported(env)
}
