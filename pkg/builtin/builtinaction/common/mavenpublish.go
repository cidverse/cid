package common

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/mavenrepo"
	"github.com/cidverse/cid/pkg/lib/secret"
	"github.com/cidverse/cid/pkg/lib/sigstore"
	"github.com/cidverse/cid/pkg/util"
)

const (
	// ArtifactTypeMavenReleaseBundle is the signed maven bundle of a release (maven-bundle-sign), a release asset.
	ArtifactTypeMavenReleaseBundle = "maven-release-bundle"
)

// mavenPublishHTTPTimeout is the timeout of a single request to the maven repository.
const mavenPublishHTTPTimeout = 5 * time.Minute

// MavenBundles returns the module's bundles of the artifact type (maven-bundle / maven-release-bundle).
func MavenBundles(sdk actionsdk.SDKClient, module string, artifactType string) ([]*actionsdk.Artifact, error) {
	bundles, err := sdk.ArtifactListV1(actionsdk.ArtifactListRequest{Query: fmt.Sprintf(`artifact_type == %q && module == %q`, artifactType, module)})
	if err != nil {
		return nil, fmt.Errorf("failed to list %s artifacts: %w", artifactType, err)
	}
	return bundles, nil
}

// readMavenBundle downloads and parses a bundle artifact, it must contain at least one pom.
func readMavenBundle(sdk actionsdk.SDKClient, artifact *actionsdk.Artifact) (*mavenrepo.Bundle, error) {
	content, err := sdk.ArtifactDownloadByteArrayV1(actionsdk.ArtifactDownloadByteArrayRequest{ID: artifact.ArtifactID})
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve maven bundle %s: %w", artifact.ArtifactID, err)
	}
	bundle, err := mavenrepo.ReadBundle(content.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to read maven bundle %s: %w", artifact.ArtifactID, err)
	}
	if len(bundle.Publications()) == 0 {
		return nil, fmt.Errorf("maven bundle %s contains no pom", artifact.Name)
	}
	return bundle, nil
}

// MavenBundleSignRequest configures SignMavenBundles.
type MavenBundleSignRequest struct {
	// GPGPrivateKey is the (base64 encoded) ascii-armored key to sign every file with, no GPG signatures when empty.
	GPGPrivateKey string
	GPGPassword   string
	// Sigstore signs every file keyless (<file>.sigstore.json) with the job's OIDC identity.
	Sigstore bool
}

// SignMavenBundles signs (GPG / Sigstore) and checksums release bundles and stores them as maven-release-bundle, snapshots are skipped.
func SignMavenBundles(sdk actionsdk.SDKClient, d *actionsdk.ModuleExecutionContextV1Response, bundles []*actionsdk.Artifact, req MavenBundleSignRequest) error {
	var sigstoreSigner *sigstore.Signer
	if req.Sigstore {
		if len(SigstoreJavaEnv(d.Env)) == 0 {
			_ = sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: "no OIDC ID token available, skipping sigstore signing"})
		} else {
			tokenCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			idToken, err := sigstore.IDToken(tokenCtx, &http.Client{Timeout: 30 * time.Second}, d.Env)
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
		bundle, err := readMavenBundle(sdk, artifact)
		if err != nil {
			return err
		}
		// snapshots are never signed, e.g. a manually started release workflow on a branch
		if slices.ContainsFunc(bundle.Publications(), func(c mavenrepo.Coordinate) bool { return mavenrepo.IsSnapshot(c.Version) }) {
			_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "maven bundle contains a snapshot, not signing it", Context: map[string]interface{}{"bundle": artifact.Name}})
			continue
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

// MavenBundlePublishRequest configures PublishMavenBundles.
type MavenBundlePublishRequest struct {
	// Version every publication of the bundles must have.
	Version    string
	Repository mavenrepo.Repository
	// SnapshotAlias is an additional moving snapshot version, e.g. main-SNAPSHOT.
	SnapshotAlias string
	// CentralPublishingType of releases uploaded to the Maven Central Portal (mavenrepo.IsCentralPortal), USER_MANAGED when empty.
	CentralPublishingType string
}

// PublishMavenBundles uploads the bundles as they are (signed release bundles, snapshot bundles with a unique version).
func PublishMavenBundles(sdk actionsdk.SDKClient, bundles []*actionsdk.Artifact, req MavenBundlePublishRequest) error {
	ctx := context.Background()
	if req.Repository.Client == nil {
		req.Repository.Client = &http.Client{Timeout: mavenPublishHTTPTimeout}
	}
	logger := func(level string, message string, fields map[string]interface{}) {
		_ = sdk.LogV1(actionsdk.LogV1Request{Level: level, Message: message, Context: fields})
	}

	for _, artifact := range bundles {
		bundle, err := readMavenBundle(sdk, artifact)
		if err != nil {
			return err
		}

		// the bundle must be the publication of this version, e.g. not a stale bundle of another build
		publications := bundle.Publications()
		for _, publication := range publications {
			if publication.Version != req.Version {
				return fmt.Errorf("maven bundle %s contains %s, expected version %s", artifact.Name, publication, req.Version)
			}
		}

		if mavenrepo.IsSnapshot(req.Version) {
			// alias first, so latest in the metadata is the commit version
			if req.SnapshotAlias != "" {
				aliasBundle, retargetErr := bundle.Retarget(req.Version, req.SnapshotAlias)
				if retargetErr != nil {
					return fmt.Errorf("failed to create %s snapshot of %s: %w", req.SnapshotAlias, artifact.Name, retargetErr)
				}
				if err = deploySnapshot(ctx, sdk, req.Repository, aliasBundle, artifact.Name, req.SnapshotAlias, logger); err != nil {
					return err
				}
			}
			if err = deploySnapshot(ctx, sdk, req.Repository, bundle, artifact.Name, req.Version, logger); err != nil {
				return err
			}
			continue
		}

		if mavenrepo.IsCentralPortal(req.Repository.URL) {
			if err = publishCentral(ctx, sdk, req, bundle, artifact.Name, logger); err != nil {
				return err
			}
			continue
		}

		_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "uploading maven bundle", Context: map[string]interface{}{"bundle": artifact.Name, "repository": req.Repository.URL, "publications": len(publications)}})
		result, err := req.Repository.Deploy(ctx, bundle, time.Now(), logger)
		if err != nil {
			return fmt.Errorf("failed to publish maven bundle %s: %w", artifact.Name, err)
		}
		_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "published maven bundle", Context: map[string]interface{}{"bundle": artifact.Name, "uploaded": len(result.Uploaded), "skipped": len(result.Skipped)}})
	}

	return nil
}

// publishCentral uploads a signed release bundle to the Maven Central Portal and waits for its validation.
func publishCentral(ctx context.Context, sdk actionsdk.SDKClient, req MavenBundlePublishRequest, bundle *mavenrepo.Bundle, name string, logger mavenrepo.Logger) error {
	if err := mavenrepo.CheckCentralSignatures(bundle); err != nil {
		return err
	}
	publishingType := req.CentralPublishingType
	if publishingType == "" {
		publishingType = mavenrepo.CentralPublishingUserManaged
	}
	portal := mavenrepo.CentralPortal{
		URL:      req.Repository.URL,
		Username: req.Repository.Username,
		Password: req.Repository.Password,
		Client:   req.Repository.Client,
	}
	deployment, err := portal.Publish(ctx, name, bundle, publishingType, logger)
	if err != nil {
		return err
	}
	if publishingType == mavenrepo.CentralPublishingUserManaged {
		_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "maven central deployment validated, publish it in the maven central portal", Context: map[string]interface{}{"bundle": name, "deployment": deployment.ID, "url": mavenrepo.CentralDeploymentsURL, "purls": deployment.PURLs}})
	} else {
		_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "maven central deployment is being published", Context: map[string]interface{}{"bundle": name, "deployment": deployment.ID, "purls": deployment.PURLs}})
	}
	return nil
}

func deploySnapshot(ctx context.Context, sdk actionsdk.SDKClient, repo mavenrepo.Repository, bundle *mavenrepo.Bundle, name string, version string, logger mavenrepo.Logger) error {
	if err := repo.ResolveSnapshots(ctx, bundle, time.Now()); err != nil {
		return fmt.Errorf("failed to resolve snapshot version of %s: %w", name, err)
	}
	bundle.UpdateChecksums()

	_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "uploading maven snapshot bundle", Context: map[string]interface{}{"bundle": name, "version": version, "repository": repo.URL}})
	result, err := repo.Deploy(ctx, bundle, time.Now(), logger)
	if err != nil {
		return fmt.Errorf("failed to publish maven bundle %s as %s: %w", name, version, err)
	}
	_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "published maven snapshot bundle", Context: map[string]interface{}{"bundle": name, "version": version, "uploaded": len(result.Uploaded)}})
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
