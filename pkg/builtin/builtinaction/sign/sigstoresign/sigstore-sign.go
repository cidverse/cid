package sigstoresign

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/core/provenance"
	"github.com/cidverse/cid/pkg/lib/sigstore"
	"github.com/cidverse/cid/pkg/util"
	"github.com/cidverse/normalizeci/pkg/envstruct"
	nci "github.com/cidverse/normalizeci/pkg/ncispec/v1"
)

const URI = "builtin://actions/sigstore-sign"

// statementSigner signs an in-toto statement and returns a Sigstore bundle (JSON).
type statementSigner interface {
	SignStatement(statement []byte) ([]byte, error)
}

type Action struct {
	Sdk actionsdk.SDKClient

	// test hooks, nil uses the real GitHub Actions token endpoint / Sigstore public-good instance
	idToken    func(ctx context.Context, env map[string]string) (string, error)
	newSigner  func(idToken string, cacheDir string) (statementSigner, error)
	httpClient *http.Client // github attestation upload
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name:        "sigstore-sign",
		Description: "Generates one SLSA provenance statement covering every release binary, SBOM and Maven Central Portal bundle (the zip and every file in it, named by its repository path), signs it keyless with Sigstore using the CI job's OIDC identity (GitHub Actions / GitLab CI) and stores the bundle as " + common.ReleaseAttestationFileName + ". On github.com a second statement of the GitHub workflow build type is signed and stored as GitHub artifact attestation.",
		Category:    "publish",
		Scope:       actionsdk.ActionScopeProject,
		Rules: []actionsdk.ActionRule{
			{
				// enabled by default on github.com / gitlab.com (public Fulcio trusts their OIDC issuers, not self-hosted GitLab),
				// opt-out with CID_SIGSTORE_SIGN=false. A configured GPG key (sign-artifacts) takes precedence: checked at plan
				// time only, declaring GPG_PRIVATE_KEY here would make the GitHub workflow template pass the key into this job.
				// The workflow config limits it to release workflows of projects with binaries or SBOMs.
				Type:       "cel",
				Expression: `(hasPrefix(ENV["NCI_REPOSITORY_REMOTE"], "https://github.com/") || hasPrefix(ENV["NCI_REPOSITORY_REMOTE"], "https://gitlab.com/")) && getMapValue(ENV, "CID_SIGSTORE_SIGN") != "false" && getMapValue(ENV, "GPG_PRIVATE_KEY") == ""`,
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: append([]actionsdk.ActionAccessEnv{
				{
					Name:        common.SigstoreSignEnv,
					Description: "Set to false to disable keyless Sigstore signing (also skipped when GPG_PRIVATE_KEY is set). Signing records the repository and workflow in the public Rekor transparency log.",
				},
				// runner-provided, identify the builder in the provenance (provenance.builderID)
				{
					Name:        "^GITHUB_SERVER_URL$",
					Description: "GitHub server URL (runner-provided).",
					Pattern:     true,
				},
				{
					Name:        "^GITHUB_WORKFLOW_REF$",
					Description: "GitHub workflow reference (runner-provided).",
					Pattern:     true,
				},
				// github artifact attestation upload (runner-provided, GITHUB_TOKEN is passed to every generated job)
				{
					Name:        "GITHUB_TOKEN",
					Description: "GitHub token with attestations: write, stores the GitHub workflow provenance as GitHub artifact attestation.",
					Secret:      true,
				},
				{
					Name:        "^GITHUB_ACTIONS$",
					Description: "Set to true in GitHub Actions (runner-provided).",
					Pattern:     true,
				},
				{
					Name:        "^GITHUB_REPOSITORY$",
					Description: "GitHub repository owner/name (runner-provided).",
					Pattern:     true,
				},
				{
					Name:        "^GITHUB_API_URL$",
					Description: "GitHub API URL (runner-provided).",
					Pattern:     true,
				},
				{
					Name:        "^CI_RUNNER_ID$",
					Description: "GitLab runner id (runner-provided).",
					Pattern:     true,
				},
			}, common.SigstoreIDTokenAccessEnv...),
			IDTokens: common.SigstoreIDTokens,
			Network: slices.Concat(common.NetworkSigstore, []actionsdk.ActionAccessNetwork{
				{Host: "api.github.com:443"}, // github artifact attestation upload
			}),
			Resources: []actionsdk.ActionAccessResource{
				actionsdk.ResourceAttestations,
			},
		},
		Input: actionsdk.ActionInput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type: "binary",
				},
				{
					Type:   common.SBOMArtifactType,
					Format: common.SBOMFormatCycloneDX,
				},
				{
					Type:   common.SBOMArtifactType,
					Format: common.SBOMFormatSPDX,
				},
				{
					Type:   common.ArtifactTypeMavenBundle,
					Format: common.ArtifactFormatZip,
				},
				// the per-binary provenance is stored by the build step next to its binary and arrives with the binary input
			},
		},
		Output: actionsdk.ActionOutput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   "signature",
					Format: "sigstore",
				},
			},
		},
	}
}

func (a Action) Execute() (err error) {
	// query action data
	d, err := a.Sdk.ProjectExecutionContextV1()
	if err != nil {
		return err
	}

	artifacts, err := a.Sdk.ArtifactListV1(actionsdk.ArtifactListRequest{Query: common.SigstoreSubjectQuery})
	if err != nil {
		return err
	}
	var subjects, buildProvenance []*actionsdk.Artifact
	for _, artifact := range artifacts {
		if common.IsProvenance(artifact) {
			buildProvenance = append(buildProvenance, artifact)
		} else {
			subjects = append(subjects, artifact)
		}
	}
	if len(subjects) == 0 {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "no binary, sbom or maven bundle artifacts found, skipping sigstore signing"})
		return nil
	}

	// release statement: every binary, sbom and bundle under its release asset name, the files of a maven bundle under
	// their repository path, with the build steps' provenance merged in
	assetNames := common.ReleaseFileNames(subjects)
	releaseSubjects := make([]provenance.ReleaseSubject, 0, len(subjects))
	for _, artifact := range subjects {
		if artifact.Type == common.ArtifactTypeMavenBundle {
			bundleSubjects, bundleErr := a.mavenBundleSubjects(artifact, assetNames[artifact.ArtifactID])
			if bundleErr != nil {
				return bundleErr
			}
			releaseSubjects = append(releaseSubjects, bundleSubjects...)
			continue
		}

		digest, digestErr := a.artifactSHA256(d, artifact, assetNames[artifact.ArtifactID])
		if digestErr != nil {
			return digestErr
		}
		releaseSubjects = append(releaseSubjects, provenance.ReleaseSubject{
			Name:   assetNames[artifact.ArtifactID],
			SHA256: digest,
			Module: artifact.Module,
			Step:   artifact.StepSlug,
			Type:   artifact.Type,
			Format: artifact.Format,
		})
	}
	buildStatements := make([][]byte, 0, len(buildProvenance))
	for _, artifact := range buildProvenance {
		content, dlErr := a.Sdk.ArtifactDownloadByteArrayV1(actionsdk.ArtifactDownloadByteArrayRequest{ID: artifact.ArtifactID})
		if dlErr != nil {
			return fmt.Errorf("failed to retrieve provenance %s: %w", artifact.ArtifactID, dlErr)
		}
		buildStatements = append(buildStatements, content.Bytes)
	}

	var spec nci.Spec
	if specErr := envstruct.EnvMapToStruct(&spec, d.Env); specErr != nil {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: "failed to read nci spec, provenance may be incomplete", Context: map[string]interface{}{"error": specErr.Error()}})
	}
	statement, err := provenance.GenerateReleaseStatement(releaseSubjects, provenance.Input{NCI: spec, Env: d.Env}, buildStatements, d.InputTools)
	if err != nil {
		return fmt.Errorf("failed to generate release provenance: %w", err)
	}

	// identity token for the job
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	idTokenFn := a.idToken
	if idTokenFn == nil {
		idTokenFn = func(ctx context.Context, env map[string]string) (string, error) {
			return sigstore.IDToken(ctx, &http.Client{Timeout: 30 * time.Second}, env)
		}
	}
	idToken, err := idTokenFn(ctx, d.Env)
	if err != nil {
		return err
	}
	// GitLab's SIGSTORE_ID_TOKEN is redacted as a declared secret, a token requested from GitHub Actions is not
	util.ProtectSecret(idToken)

	newSignerFn := a.newSigner
	if newSignerFn == nil {
		newSignerFn = func(idToken string, cacheDir string) (statementSigner, error) {
			return sigstore.NewSigner(idToken, cacheDir)
		}
	}
	signer, err := newSignerFn(idToken, actionsdk.JoinPath(d.Config.TempDir, "sigstore-tuf"))
	if err != nil {
		return err
	}

	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "signing release provenance with sigstore", Context: map[string]interface{}{"subject_count": len(releaseSubjects), "build_provenance_count": len(buildStatements)}})
	bundle, err := signer.SignStatement(statement)
	if err != nil {
		return fmt.Errorf("failed to sign release provenance: %w", err)
	}
	a.logTransparencyLogEntries(bundle)

	_, _, err = a.Sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{
		File:         actionsdk.JoinPath(d.Config.TempDir, common.ReleaseAttestationFileName),
		ContentBytes: bundle,
		Module:       common.ReleaseAttestationModule,
		Type:         "signature",
		Format:       "sigstore",
	})
	if err != nil {
		return fmt.Errorf("failed to store sigstore bundle: %w", err)
	}

	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "signed release provenance", Context: map[string]interface{}{"bundle": common.ReleaseAttestationFileName}})

	a.publishGitHubAttestation(d.Env, idToken, signer, statement)
	return nil
}

// artifactSHA256 returns the recorded digest of the artifact, or downloads and hashes it when none was recorded.
func (a Action) artifactSHA256(d *actionsdk.ProjectExecutionContextV1Response, artifact *actionsdk.Artifact, assetName string) (string, error) {
	if artifact.SHA256 != "" {
		return artifact.SHA256, nil
	}

	targetFile := actionsdk.JoinPath(d.Config.TempDir, assetName)
	if _, err := a.Sdk.ArtifactDownloadV1(actionsdk.ArtifactDownloadRequest{ID: artifact.ArtifactID, TargetFile: targetFile}); err != nil {
		return "", fmt.Errorf("failed to retrieve artifact %s: %w", artifact.ArtifactID, err)
	}
	digest, err := common.SHA256File(targetFile)
	if err != nil {
		return "", fmt.Errorf("failed to hash artifact %s: %w", artifact.ArtifactID, err)
	}
	return digest, nil
}

// mavenBundleSubjects returns the subjects of a Maven Central Portal bundle: the zip itself and every file in it, named
// by its maven repository path (e.g. `com/example/lib/1.0.0/lib-1.0.0.jar`), so a file downloaded from a maven
// repository verifies against the release attestation by digest.
func (a Action) mavenBundleSubjects(artifact *actionsdk.Artifact, assetName string) ([]provenance.ReleaseSubject, error) {
	content, err := a.Sdk.ArtifactDownloadByteArrayV1(actionsdk.ArtifactDownloadByteArrayRequest{ID: artifact.ArtifactID})
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve maven bundle %s: %w", artifact.ArtifactID, err)
	}
	entries, err := common.MavenBundleEntries(content.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to read maven bundle %s: %w", artifact.ArtifactID, err)
	}

	digest := artifact.SHA256
	if digest == "" {
		sum := sha256.Sum256(content.Bytes)
		digest = hex.EncodeToString(sum[:])
	}
	subjects := []provenance.ReleaseSubject{{
		Name:   assetName,
		SHA256: digest,
		Module: artifact.Module,
		Step:   artifact.StepSlug,
		Type:   artifact.Type,
		Format: artifact.Format,
	}}
	for _, entry := range entries {
		subjects = append(subjects, provenance.ReleaseSubject{
			Name:   entry.Path,
			SHA256: entry.SHA256,
			Module: artifact.Module,
			Step:   artifact.StepSlug,
			Bundle: assetName,
		})
	}
	return subjects, nil
}

// logTransparencyLogEntries logs the Rekor entries of the bundle, with a search.sigstore.dev link where available.
func (a Action) logTransparencyLogEntries(bundle []byte) {
	entries, err := sigstore.TransparencyLogEntries(bundle)
	if err != nil {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: "failed to read transparency log entries from sigstore bundle", Context: map[string]interface{}{"error": err.Error()}})
		return
	}
	for _, entry := range entries {
		ctx := map[string]interface{}{"log_index": entry.LogIndex, "kind": entry.Kind + "/" + entry.KindVersion}
		if entry.SearchURL != "" {
			ctx["url"] = entry.SearchURL
		}
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "uploaded to rekor transparency log", Context: ctx})
	}
}
