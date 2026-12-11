package sigstoresign

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/core/provenance"
	"github.com/google/go-github/v93/github"
)

const (
	githubDotCom    = "https://github.com"
	githubDotComAPI = "https://api.github.com"
)

// githubAttestationTarget is the repository a Sigstore bundle is stored as GitHub artifact attestation for.
type githubAttestationTarget struct {
	APIURL     string // e.g. https://api.github.com
	Repository string // owner/name
	Token      string // GITHUB_TOKEN with attestations: write
}

// newGitHubAttestationTarget returns the attestation target of the current GitHub Actions job on github.com, false
// outside of GitHub Actions, on GitHub Enterprise Server (no artifact attestations) or without a token.
func newGitHubAttestationTarget(env map[string]string) (githubAttestationTarget, bool) {
	if env["GITHUB_ACTIONS"] != "true" || env["GITHUB_REPOSITORY"] == "" || env["GITHUB_TOKEN"] == "" {
		return githubAttestationTarget{}, false
	}
	if serverURL := strings.TrimSuffix(env["GITHUB_SERVER_URL"], "/"); serverURL != "" && serverURL != githubDotCom {
		return githubAttestationTarget{}, false
	}

	apiURL := strings.TrimSuffix(env["GITHUB_API_URL"], "/")
	if apiURL == "" {
		apiURL = githubDotComAPI
	}
	return githubAttestationTarget{APIURL: apiURL, Repository: env["GITHUB_REPOSITORY"], Token: env["GITHUB_TOKEN"]}, true
}

// uploadGitHubAttestation stores a Sigstore bundle as artifact attestation of the repository
// (POST /repos/{owner}/{repo}/attestations), which makes it visible on github.com and verifiable with
// `gh attestation verify <file> -R owner/repo`. Returns the attestation id. go-github only lists attestations, the
// request goes through its generic client (auth, api version, error responses).
func uploadGitHubAttestation(ctx context.Context, httpClient *http.Client, target githubAttestationTarget, bundle []byte) (int64, error) {
	owner, repo, ok := strings.Cut(target.Repository, "/")
	if !ok || owner == "" || repo == "" {
		return 0, fmt.Errorf("invalid repository %q, expected owner/name", target.Repository)
	}

	// go-github wraps the transport of the given client with the token, keep the caller's client untouched
	clientCopy := *httpClient
	client, err := github.NewClient(
		github.WithHTTPClient(&clientCopy),
		github.WithAuthToken(target.Token),
		github.WithURLs(&target.APIURL, nil),
	)
	if err != nil {
		return 0, fmt.Errorf("failed to create github client: %w", err)
	}

	// own body type: github.Attestation would also send repository_id, which isn't a request parameter
	body := struct {
		Bundle json.RawMessage `json:"bundle"`
	}{Bundle: bundle}
	req, err := client.NewRequest(ctx, http.MethodPost, fmt.Sprintf("repos/%s/%s/attestations", owner, repo), body)
	if err != nil {
		return 0, fmt.Errorf("failed to create github attestation request: %w", err)
	}

	var result struct {
		ID int64 `json:"id"`
	}
	if _, err = client.Do(req, &result); err != nil {
		return 0, fmt.Errorf("failed to upload github attestation: %w", err)
	}
	return result.ID, nil
}

// githubWorkflowClaims decodes the workflow claims of a GitHub Actions OIDC token. The signature isn't verified: the
// token comes from the runner and Fulcio verifies it when issuing the signing certificate.
func githubWorkflowClaims(idToken string) (provenance.GitHubWorkflowClaims, error) {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return provenance.GitHubWorkflowClaims{}, fmt.Errorf("id token is no jwt")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return provenance.GitHubWorkflowClaims{}, fmt.Errorf("failed to decode id token payload: %w", err)
	}
	var claims provenance.GitHubWorkflowClaims
	if err = json.Unmarshal(payload, &claims); err != nil {
		return provenance.GitHubWorkflowClaims{}, fmt.Errorf("failed to parse id token claims: %w", err)
	}
	return claims, nil
}

// publishGitHubAttestation signs the release statement converted to the GitHub workflow build type and
// uploads it as GitHub artifact attestation when running in GitHub Actions on github.com. The API rejects other build
// types, so the release attestation (cid build type) can't be uploaded itself. Failures only warn: attestations of
// private / internal repositories need GitHub Enterprise Cloud, and the release attestation is a release asset either way.
func (a Action) publishGitHubAttestation(env map[string]string, idToken string, signer statementSigner, releaseStatement []byte) {
	target, ok := newGitHubAttestationTarget(env)
	if !ok {
		return
	}
	warn := func(message string, err error) {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: message, Context: map[string]interface{}{"error": err.Error()}})
	}

	claims, err := githubWorkflowClaims(idToken)
	if err != nil {
		warn("failed to read github workflow claims, skipping github artifact attestation", err)
		return
	}
	statement, err := provenance.GenerateGitHubWorkflowStatement(releaseStatement, env["GITHUB_SERVER_URL"], claims)
	if err != nil {
		warn("failed to generate github workflow provenance, skipping github artifact attestation", err)
		return
	}
	bundle, err := signer.SignStatement(statement)
	if err != nil {
		warn("failed to sign github workflow provenance, skipping github artifact attestation", err)
		return
	}
	a.logTransparencyLogEntries(bundle)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := a.httpClient
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	id, err := uploadGitHubAttestation(ctx, client, target, bundle)
	if err != nil {
		warn("failed to store github workflow provenance as github artifact attestation", err)
		return
	}
	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "stored github workflow provenance as github artifact attestation", Context: map[string]interface{}{"id": id, "url": fmt.Sprintf("%s/%s/attestations/%d", githubDotCom, target.Repository, id)}})
}
