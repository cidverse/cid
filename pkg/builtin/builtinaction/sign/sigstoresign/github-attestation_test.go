package sigstoresign

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func githubEnv(apiURL string) map[string]string {
	return map[string]string{
		"GITHUB_ACTIONS":    "true",
		"GITHUB_SERVER_URL": "https://github.com",
		"GITHUB_API_URL":    apiURL,
		"GITHUB_REPOSITORY": "cidverse/cid",
		"GITHUB_TOKEN":      "gh-token",
	}
}

func TestNewGitHubAttestationTarget(t *testing.T) {
	target, ok := newGitHubAttestationTarget(githubEnv("https://api.github.com/"))
	require.True(t, ok)
	assert.Equal(t, githubAttestationTarget{APIURL: "https://api.github.com", Repository: "cidverse/cid", Token: "gh-token"}, target)

	// api url defaults to github.com
	env := githubEnv("")
	target, ok = newGitHubAttestationTarget(env)
	require.True(t, ok)
	assert.Equal(t, "https://api.github.com", target.APIURL)

	// not in github actions (e.g. a GITHUB_TOKEN project variable on gitlab)
	env = githubEnv("")
	delete(env, "GITHUB_ACTIONS")
	_, ok = newGitHubAttestationTarget(env)
	assert.False(t, ok)

	// no token
	env = githubEnv("")
	delete(env, "GITHUB_TOKEN")
	_, ok = newGitHubAttestationTarget(env)
	assert.False(t, ok)

	// github enterprise server has no artifact attestations
	env = githubEnv("https://ghes.example.com/api/v3")
	env["GITHUB_SERVER_URL"] = "https://ghes.example.com"
	_, ok = newGitHubAttestationTarget(env)
	assert.False(t, ok)
}

func TestUploadGitHubAttestation(t *testing.T) {
	bundle := `{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json","dsseEnvelope":{"payloadType":"application/vnd.in-toto+json"}}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/repos/cidverse/cid/attestations", r.URL.Path)
		assert.Equal(t, "Bearer gh-token", r.Header.Get("Authorization"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var req struct {
			Bundle json.RawMessage `json:"bundle"`
		}
		require.NoError(t, json.Unmarshal(body, &req))
		assert.JSONEq(t, bundle, string(req.Bundle), "the bundle is sent unchanged")

		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":42}`))
	}))
	defer server.Close()

	id, err := uploadGitHubAttestation(context.Background(), server.Client(), githubAttestationTarget{APIURL: server.URL, Repository: "cidverse/cid", Token: "gh-token"}, []byte(bundle))
	require.NoError(t, err)
	assert.Equal(t, int64(42), id)
}

func TestUploadGitHubAttestationError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"Resource not accessible by integration"}`))
	}))
	defer server.Close()

	_, err := uploadGitHubAttestation(context.Background(), server.Client(), githubAttestationTarget{APIURL: server.URL, Repository: "cidverse/cid", Token: "gh-token"}, []byte(`{}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "403")
	assert.Contains(t, err.Error(), "Resource not accessible by integration")
}

func TestUploadGitHubAttestationInvalidBundle(t *testing.T) {
	_, err := uploadGitHubAttestation(context.Background(), http.DefaultClient, githubAttestationTarget{APIURL: "http://127.0.0.1:1", Repository: "cidverse/cid", Token: "gh-token"}, []byte(`not json`))
	require.Error(t, err)
}

// TestSigstoreSignGitHubAttestation checks that the signed bundle is stored as github attestation and that a failed
// upload doesn't fail the action.
func TestSigstoreSignGitHubAttestation(t *testing.T) {
	for _, status := range []int{http.StatusCreated, http.StatusNotFound} {
		var uploaded []byte
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			var req struct {
				Bundle json.RawMessage `json:"bundle"`
			}
			_ = json.Unmarshal(body, &req)
			uploaded = req.Bundle
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"id":7}`))
		}))

		data := common.TestProjectData()
		data.Config.TempDir = t.TempDir()
		for k, v := range githubEnv(server.URL) {
			data.Env[k] = v
		}

		sdk := common.TestSetup(t)
		sdk.On("ProjectExecutionContextV1").Return(data, nil)
		sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.SignableArtifactQuery}).Return([]*actionsdk.Artifact{
			{ArtifactID: "root|binary|linux_amd64", Module: "root", Name: "linux_amd64", Type: "binary", SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		}, nil)
		var stored []byte
		sdk.On("ArtifactUploadV1", mock.Anything).Run(func(args mock.Arguments) {
			stored = args.Get(0).(actionsdk.ArtifactUploadRequest).ContentBytes
		}).Return("", "hash", nil).Once()

		action := Action{
			Sdk:        sdk,
			idToken:    func(context.Context, map[string]string) (string, error) { return "id-token", nil },
			newSigner:  func(string, string) (statementSigner, error) { return fakeSigner{}, nil },
			httpClient: server.Client(),
		}
		require.NoError(t, action.Execute(), "status %d", status)
		assert.JSONEq(t, string(stored), string(uploaded), "the stored bundle is uploaded as attestation")

		server.Close()
	}
}

func TestMetadataGitHubAttestation(t *testing.T) {
	metadata := Action{}.Metadata()
	assert.Contains(t, metadata.Access.Resources, actionsdk.ResourceAttestations)
	assert.Contains(t, metadata.Access.Network, actionsdk.ActionAccessNetwork{Host: "api.github.com:443"})
	for _, env := range metadata.Access.Environment {
		switch env.Name {
		case "^GITHUB_ACTIONS$", "^GITHUB_REPOSITORY$", "^GITHUB_API_URL$":
			assert.True(t, env.Pattern, "%s must be a pattern so the github workflow template doesn't override the runner value", env.Name)
		case "GITHUB_TOKEN":
			assert.True(t, env.Secret)
		}
	}
}
