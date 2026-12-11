package provenance

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	nci "github.com/cidverse/normalizeci/pkg/ncispec/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func githubTestClaims() GitHubWorkflowClaims {
	return GitHubWorkflowClaims{
		Ref:               "refs/tags/v1.0.0",
		SHA:               "0123456789abcdef0123456789abcdef01234567",
		Repository:        "cidverse/cid",
		RepositoryID:      "1",
		RepositoryOwnerID: "2",
		EventName:         "push",
		RunnerEnvironment: "github-hosted",
		WorkflowRef:       "cidverse/cid/.github/workflows/cid-release.yml@refs/tags/v1.0.0",
		JobWorkflowRef:    "cidverse/cid/.github/workflows/cid-release.yml@refs/tags/v1.0.0",
		RunID:             "42",
		RunAttempt:        "1",
	}
}

func TestGenerateGitHubWorkflowStatement(t *testing.T) {
	spec := nci.Spec{ServiceSlug: serviceGitHubActions}
	spec.Repository.Kind = "git"
	spec.Repository.Remote = "https://github.com/cidverse/cid.git"
	spec.Commit.Hash = "0123456789abcdef0123456789abcdef01234567"
	spec.Commit.RefVCS = "refs/tags/v1.0.0"
	spec.Pipeline.Id = "42"
	spec.Pipeline.Url = "https://github.com/cidverse/cid/actions/runs/42"
	release, err := GenerateReleaseStatement([]ReleaseSubject{
		{Name: "linux_amd64", SHA256: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Module: "cli", Type: "binary"},
	}, Input{NCI: spec, Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}, nil, []actionsdk.ExecutedTool{
		{Name: "golang", URI: "oci://docker.io/library/golang@sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"},
	})
	require.NoError(t, err)

	out, err := GenerateGitHubWorkflowStatement(release, "https://github.com/", githubTestClaims())
	require.NoError(t, err)

	var statement struct {
		Subject []struct {
			Name        string            `json:"name"`
			Annotations map[string]string `json:"annotations"`
		} `json:"subject"`
		PredicateType string `json:"predicateType"`
		Predicate     struct {
			BuildDefinition struct {
				BuildType            string                    `json:"buildType"`
				ExternalParameters   map[string]any            `json:"externalParameters"`
				InternalParameters   map[string]map[string]any `json:"internalParameters"`
				ResolvedDependencies []struct {
					URI    string            `json:"uri"`
					Digest map[string]string `json:"digest"`
				} `json:"resolvedDependencies"`
			} `json:"buildDefinition"`
			RunDetails struct {
				Builder struct {
					ID      string            `json:"id"`
					Version map[string]string `json:"version"`
				} `json:"builder"`
				Metadata struct {
					InvocationID string `json:"invocationId"`
					FinishedOn   string `json:"finishedOn"`
				} `json:"metadata"`
			} `json:"runDetails"`
		} `json:"predicate"`
	}
	require.NoError(t, json.Unmarshal(out, &statement))

	// subjects with annotations kept
	require.Len(t, statement.Subject, 1)
	assert.Equal(t, "linux_amd64", statement.Subject[0].Name)
	assert.Equal(t, "cli", statement.Subject[0].Annotations[AnnotationModule])

	// fields of the github build type
	bd := statement.Predicate.BuildDefinition
	assert.Equal(t, PredicateType, statement.PredicateType)
	assert.Equal(t, GitHubWorkflowBuildType, bd.BuildType)
	assert.Equal(t, map[string]any{"workflow": map[string]any{"ref": "refs/tags/v1.0.0", "repository": "https://github.com/cidverse/cid", "path": ".github/workflows/cid-release.yml"}}, bd.ExternalParameters)
	assert.Equal(t, map[string]any{"event_name": "push", "repository_id": "1", "repository_owner_id": "2", "runner_environment": "github-hosted"}, bd.InternalParameters["github"])
	assert.Equal(t, "https://github.com/cidverse/cid/.github/workflows/cid-release.yml@refs/tags/v1.0.0", statement.Predicate.RunDetails.Builder.ID)
	assert.Equal(t, "https://github.com/cidverse/cid/actions/runs/42/attempts/1", statement.Predicate.RunDetails.Metadata.InvocationID)

	// cid details kept
	assert.Equal(t, "github-actions", bd.InternalParameters["cid"]["platform"].(map[string]any)["service"])
	assert.NotEmpty(t, statement.Predicate.RunDetails.Builder.Version["cid"])
	assert.Equal(t, "2026-01-02T03:04:05Z", statement.Predicate.RunDetails.Metadata.FinishedOn)

	// source in the build type's form first and only once, the tools follow
	require.Len(t, bd.ResolvedDependencies, 2)
	assert.Equal(t, "git+https://github.com/cidverse/cid@refs/tags/v1.0.0", bd.ResolvedDependencies[0].URI)
	assert.Equal(t, map[string]string{"gitCommit": "0123456789abcdef0123456789abcdef01234567"}, bd.ResolvedDependencies[0].Digest)
	assert.Contains(t, bd.ResolvedDependencies[1].URI, "golang@sha256:")
}

func TestGenerateGitHubWorkflowStatementErrors(t *testing.T) {
	_, err := GenerateGitHubWorkflowStatement([]byte(`{}`), "", GitHubWorkflowClaims{Repository: "cidverse/cid"})
	assert.Error(t, err, "incomplete claims")
	_, err = GenerateGitHubWorkflowStatement([]byte(`not json`), "", githubTestClaims())
	assert.Error(t, err, "invalid release statement")
}
