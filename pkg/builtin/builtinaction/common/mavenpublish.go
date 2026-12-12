package common

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/mavenrepo"
	"github.com/cidverse/cid/pkg/lib/secret"
	"github.com/cidverse/cid/pkg/lib/sigstore"
	"github.com/cidverse/cid/pkg/util"
)

const (
	// ArtifactTypeMavenReleaseBundle is the artifact type of the maven bundle as published by a publish action: the
	// build's ArtifactTypeMavenBundle with signatures (.asc, .sigstore.json) and checksums of every file. Release asset.
	ArtifactTypeMavenReleaseBundle = "maven-release-bundle"
)

// mavenPublishHTTPTimeout is the timeout of a single request to the maven repository.
const mavenPublishHTTPTimeout = 5 * time.Minute

// MavenBundlesToPublish returns the maven bundles of the module to upload instead of publishing with the build tool:
// the bundles the build stored, for release versions. nil (publish with the build tool) for snapshots, they need unique
// (timestamped) versions and version level metadata, and when the build stored no bundle.
func MavenBundlesToPublish(sdk actionsdk.SDKClient, module string, version string) ([]*actionsdk.Artifact, error) {
	if mavenrepo.IsSnapshot(version) {
		_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "snapshot version, publishing with the build tool", Context: map[string]interface{}{"version": version}})
		return nil, nil
	}

	bundles, err := sdk.ArtifactListV1(actionsdk.ArtifactListRequest{Query: fmt.Sprintf(`artifact_type == %q && module == %q`, ArtifactTypeMavenBundle, module)})
	if err != nil {
		return nil, fmt.Errorf("failed to list maven bundles: %w", err)
	}
	if len(bundles) == 0 {
		_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "no maven bundle found, publishing with the build tool"})
		return nil, nil
	}
	return bundles, nil
}

// MavenBundlePublishRequest configures PublishMavenBundles.
type MavenBundlePublishRequest struct {
	// Version every publication of the bundles must have.
	Version    string
	Repository mavenrepo.Repository
	// GPGPrivateKey is the (base64 encoded) ascii-armored key to sign every file with, no GPG signatures when empty.
	GPGPrivateKey string
	GPGPassword   string
	// Sigstore signs every file keyless (<file>.sigstore.json) with the job's OIDC identity.
	Sigstore bool
}

// PublishMavenBundles signs the bundles (GPG / Sigstore, signatures already in a bundle are kept), replaces their
// checksums, uploads them to the repository and stores each signed bundle as ArtifactTypeMavenReleaseBundle.
// The publications are uploaded as built, so they match the release attestation and SBOM by digest.
func PublishMavenBundles(sdk actionsdk.SDKClient, d *actionsdk.ModuleExecutionContextV1Response, bundles []*actionsdk.Artifact, req MavenBundlePublishRequest) error {
	ctx := context.Background()
	httpClient := &http.Client{Timeout: mavenPublishHTTPTimeout}
	if req.Repository.Client == nil {
		req.Repository.Client = httpClient
	}
	logger := func(level string, message string, fields map[string]interface{}) {
		_ = sdk.LogV1(actionsdk.LogV1Request{Level: level, Message: message, Context: fields})
	}

	var sigstoreSigner *sigstore.Signer
	if req.Sigstore {
		if len(SigstoreJavaEnv(d.Env)) == 0 {
			_ = sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: "no OIDC ID token available, skipping sigstore signing"})
		} else {
			tokenCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			idToken, err := sigstore.IDToken(tokenCtx, httpClient, d.Env)
			cancel()
			if err != nil {
				return err
			}
			// GitLab's SIGSTORE_ID_TOKEN is redacted as a declared secret, a token requested from GitHub Actions is not
			util.ProtectSecret(idToken)
			if sigstoreSigner, err = sigstore.NewSigner(idToken, actionsdk.JoinPath(d.Config.TempDir, "sigstore-tuf")); err != nil {
				return err
			}
		}
	}

	for _, artifact := range bundles {
		content, err := sdk.ArtifactDownloadByteArrayV1(actionsdk.ArtifactDownloadByteArrayRequest{ID: artifact.ArtifactID})
		if err != nil {
			return fmt.Errorf("failed to retrieve maven bundle %s: %w", artifact.ArtifactID, err)
		}
		bundle, err := mavenrepo.ReadBundle(content.Bytes)
		if err != nil {
			return fmt.Errorf("failed to read maven bundle %s: %w", artifact.ArtifactID, err)
		}

		// the bundle must be the publication of this version, e.g. not a stale bundle of another build
		publications := bundle.Publications()
		if len(publications) == 0 {
			return fmt.Errorf("maven bundle %s contains no pom", artifact.Name)
		}
		for _, publication := range publications {
			if publication.Version != req.Version {
				return fmt.Errorf("maven bundle %s contains %s, expected version %s", artifact.Name, publication, req.Version)
			}
		}

		if req.GPGPrivateKey != "" {
			count, signErr := bundle.Sign(".asc", func(c []byte) ([]byte, error) {
				signature, err := secret.SignOpenPGP(req.GPGPrivateKey, req.GPGPassword, c)
				return []byte(signature), err
			})
			if signErr != nil {
				return signErr
			}
			_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "signed maven bundle with gpg", Context: map[string]interface{}{"bundle": artifact.Name, "signatures": count}})
		}
		if sigstoreSigner != nil {
			count, signErr := bundle.Sign(sigstore.BundleExtension, sigstoreSigner.SignBlob)
			if signErr != nil {
				return signErr
			}
			_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "signed maven bundle with sigstore", Context: map[string]interface{}{"bundle": artifact.Name, "signatures": count}})
		}
		bundle.UpdateChecksums()

		_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "uploading maven bundle", Context: map[string]interface{}{"bundle": artifact.Name, "repository": req.Repository.URL, "publications": len(publications)}})
		result, err := req.Repository.Deploy(ctx, bundle, time.Now(), logger)
		if err != nil {
			return fmt.Errorf("failed to publish maven bundle %s: %w", artifact.Name, err)
		}
		_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "published maven bundle", Context: map[string]interface{}{"bundle": artifact.Name, "uploaded": len(result.Uploaded), "skipped": len(result.Skipped)}})

		releaseBundle, err := bundle.Zip()
		if err != nil {
			return fmt.Errorf("failed to write release bundle of %s: %w", artifact.Name, err)
		}
		if _, _, err = sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{
			File:         actionsdk.JoinPath(d.Config.TempDir, MavenReleaseBundleName(artifact.Name)),
			ContentBytes: releaseBundle,
			Module:       artifact.Module,
			Type:         ArtifactTypeMavenReleaseBundle,
			Format:       ArtifactFormatZip,
		}); err != nil {
			return fmt.Errorf("failed to store release bundle of %s: %w", artifact.Name, err)
		}
	}

	return nil
}

// MavenReleaseBundleName returns the file name of the signed bundle for a bundle file name, it must differ from the
// bundle's name: the release attestation covers the unsigned bundle by name and digest.
// `lib-1.0.0.bundle.zip` → `lib-1.0.0.release.bundle.zip`, `central-bundle.zip` → `central-bundle.release.zip`.
func MavenReleaseBundleName(name string) string {
	if base, ok := strings.CutSuffix(name, ".bundle.zip"); ok {
		return base + ".release.bundle.zip"
	}
	return strings.TrimSuffix(name, ".zip") + ".release.zip"
}

// GitHubPackagesMavenURL is the url prefix of maven repositories on GitHub Packages.
const GitHubPackagesMavenURL = "https://maven.pkg.github.com/"

// GitHubPackagesEnv are the runner-provided variables used to authenticate with GitHub Packages.
var GitHubPackagesEnv = []actionsdk.ActionAccessEnv{
	{
		Name:        "^GITHUB_ACTOR$",
		Description: "The GitHub actor (runner-provided), used as user for maven repositories on GitHub Packages (https://maven.pkg.github.com/).",
		Pattern:     true,
	},
	{
		Name:        "GITHUB_TOKEN",
		Description: "The GitHub token (job token, packages: write), used for maven repositories on GitHub Packages (https://maven.pkg.github.com/).",
		Secret:      true,
	},
}

// GitHubPackagesCredentials fills unset credentials with the job's GITHUB_ACTOR / GITHUB_TOKEN for GitHub Packages repositories.
func GitHubPackagesCredentials(repoURL string, username string, password string, env map[string]string) (string, string) {
	if !strings.HasPrefix(repoURL, GitHubPackagesMavenURL) {
		return username, password
	}
	if username == "" {
		// any user is accepted with the job token
		username = util.FirstNonEmpty([]string{env["GITHUB_ACTOR"], "github-actions"})
	}
	if password == "" {
		password = env["GITHUB_TOKEN"]
	}
	return username, password
}
