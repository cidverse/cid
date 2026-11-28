package sigstoresign

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cidverse/cid/pkg/core/actionsdk"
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

// publishGitHubAttestation uploads the bundle as GitHub artifact attestation when running in GitHub Actions on
// github.com. Failures only warn: attestations of private / internal repositories need GitHub Enterprise Cloud, and
// the bundle is a release asset either way.
func (a Action) publishGitHubAttestation(env map[string]string, bundle []byte) {
	target, ok := newGitHubAttestationTarget(env)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := a.httpClient
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	id, err := uploadGitHubAttestation(ctx, client, target, bundle)
	if err != nil {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: "failed to store release provenance as github artifact attestation", Context: map[string]interface{}{"error": err.Error()}})
		return
	}
	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "stored release provenance as github artifact attestation", Context: map[string]interface{}{"id": id, "url": fmt.Sprintf("%s/%s/attestations/%d", githubDotCom, target.Repository, id)}})
}
