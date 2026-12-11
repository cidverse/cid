package provenance

import (
	"fmt"
	"strings"

	slsa "github.com/in-toto/attestation/go/predicates/provenance/v1"
	attestation "github.com/in-toto/attestation/go/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
)

// GitHubWorkflowBuildType is the build type of GitHub Actions workflow provenance (actions/attest-build-provenance),
// the only build type the GitHub artifact attestation API accepts for SLSA provenance.
const GitHubWorkflowBuildType = "https://actions.github.io/buildtypes/workflow/v1"

// GitHubWorkflowClaims are the claims of a GitHub Actions OIDC token that describe the workflow run.
type GitHubWorkflowClaims struct {
	Ref               string `json:"ref"`
	SHA               string `json:"sha"`
	Repository        string `json:"repository"`
	RepositoryID      string `json:"repository_id"`
	RepositoryOwnerID string `json:"repository_owner_id"`
	EventName         string `json:"event_name"`
	RunnerEnvironment string `json:"runner_environment"`
	WorkflowRef       string `json:"workflow_ref"`
	JobWorkflowRef    string `json:"job_workflow_ref"`
	RunID             string `json:"run_id"`
	RunAttempt        string `json:"run_attempt"`
}

// GenerateGitHubWorkflowStatement converts a release statement (GenerateReleaseStatement) to the GitHub Actions workflow
// build type, serialized as JSON. Fields defined by the build type are set like actions/attest-build-provenance does
// (from the OIDC token claims); the rest of the release statement is kept: subjects with annotations, resolved
// dependencies (build provenance, tools), builder version / dependencies, run timestamps. The cid internal parameters
// move to internalParameters.cid; the cid external parameters are dropped, the build type defines all external ones.
func GenerateGitHubWorkflowStatement(releaseStatement []byte, serverURL string, claims GitHubWorkflowClaims) ([]byte, error) {
	if claims.Repository == "" || claims.Ref == "" || claims.SHA == "" || claims.WorkflowRef == "" || claims.JobWorkflowRef == "" || claims.RunID == "" {
		return nil, fmt.Errorf("github workflow claims are incomplete")
	}
	serverURL = strings.TrimSuffix(serverURL, "/")
	if serverURL == "" {
		serverURL = "https://github.com"
	}

	statement := &attestation.Statement{}
	if err := protojson.Unmarshal(releaseStatement, statement); err != nil {
		return nil, fmt.Errorf("failed to parse release statement: %w", err)
	}
	predicate, err := parseProvenanceStatement(releaseStatement)
	if err != nil {
		return nil, fmt.Errorf("failed to parse release provenance: %w", err)
	}

	// workflow_ref is `owner/repo/.github/workflows/file.yml@ref`
	workflowPath, _, _ := strings.Cut(strings.TrimPrefix(claims.WorkflowRef, claims.Repository+"/"), "@")
	external, err := structpb.NewStruct(map[string]interface{}{
		"workflow": map[string]interface{}{
			"ref":        claims.Ref,
			"repository": serverURL + "/" + claims.Repository,
			"path":       workflowPath,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to encode external parameters: %w", err)
	}
	internal, err := structpb.NewStruct(map[string]interface{}{
		"github": map[string]interface{}{
			"event_name":          claims.EventName,
			"repository_id":       claims.RepositoryID,
			"repository_owner_id": claims.RepositoryOwnerID,
			"runner_environment":  claims.RunnerEnvironment,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to encode internal parameters: %w", err)
	}
	if cidInternal := predicate.GetBuildDefinition().GetInternalParameters(); len(cidInternal.GetFields()) > 0 {
		internal.Fields["cid"] = structpb.NewStructValue(cidInternal)
	}

	// the source in the build type's form first, replacing the release statement's source entry
	deps := []*attestation.ResourceDescriptor{{
		Uri:    "git+" + serverURL + "/" + claims.Repository + "@" + claims.Ref,
		Digest: map[string]string{"gitCommit": claims.SHA},
	}}
	for _, dep := range predicate.GetBuildDefinition().GetResolvedDependencies() {
		if dep.GetDigest()["gitCommit"] == claims.SHA {
			continue
		}
		deps = append(deps, dep)
	}

	predicate.BuildDefinition.BuildType = GitHubWorkflowBuildType
	predicate.BuildDefinition.ExternalParameters = external
	predicate.BuildDefinition.InternalParameters = internal
	predicate.BuildDefinition.ResolvedDependencies = deps
	predicate.RunDetails.Builder.Id = serverURL + "/" + claims.JobWorkflowRef
	if predicate.RunDetails.Metadata == nil {
		predicate.RunDetails.Metadata = &slsa.BuildMetadata{}
	}
	predicate.RunDetails.Metadata.InvocationId = fmt.Sprintf("%s/%s/actions/runs/%s/attempts/%s", serverURL, claims.Repository, claims.RunID, claims.RunAttempt)

	if err = predicate.Validate(); err != nil {
		return nil, fmt.Errorf("invalid provenance predicate: %w", err)
	}
	predicateStruct, err := toStruct(predicate)
	if err != nil {
		return nil, err
	}
	statement.Predicate = predicateStruct

	return marshalStatement(statement)
}
