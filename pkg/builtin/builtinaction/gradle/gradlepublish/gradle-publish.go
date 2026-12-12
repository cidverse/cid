package gradlepublish

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/gradle/gradlecommon"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/mavenrepo"
	"github.com/cidverse/cid/pkg/util"
)

const URI = "builtin://actions/gradle-publish"

// publishSnapshotAlias also publishes branch snapshots as main-SNAPSHOT.
const publishSnapshotAlias = true

type Action struct {
	Sdk actionsdk.SDKClient
}

type Config struct {
	WrapperVerification                bool   `json:"wrapper_verification"             env:"WRAPPER_VERIFICATION"`
	MavenVersion                       string `json:"maven_version"                    env:"MAVEN_VERSION"`
	MavenRepositoryUrl                 string `json:"maven_repo_url"                   env:"MAVEN_REPO_URL"`
	MavenRepositoryUsername            string `json:"maven_repo_username"              env:"MAVEN_REPO_USERNAME"`
	MavenRepositoryPassword            string `json:"maven_repo_password"              env:"MAVEN_REPO_PASSWORD"`
	MavenRepositoryHeaderName          string `json:"maven_repo_header_name"           env:"MAVEN_REPO_HEADER_NAME"`
	MavenRepositoryHeaderValue         string `json:"maven_repo_header_value"          env:"MAVEN_REPO_HEADER_VALUE"`
	MavenRepositoryReleaseUrl          string `json:"maven_repo_release_url"           env:"MAVEN_REPO_RELEASE_URL"`
	MavenRepositoryReleaseUsername     string `json:"maven_repo_release_username"      env:"MAVEN_REPO_RELEASE_USERNAME"`
	MavenRepositoryReleasePassword     string `json:"maven_repo_release_password"      env:"MAVEN_REPO_RELEASE_PASSWORD"`
	MavenRepositoryReleaseHeaderName   string `json:"maven_repo_release_header_name"   env:"MAVEN_REPO_RELEASE_HEADER_NAME"`
	MavenRepositoryReleaseHeaderValue  string `json:"maven_repo_release_header_value"  env:"MAVEN_REPO_RELEASE_HEADER_VALUE"`
	MavenRepositorySnapshotUrl         string `json:"maven_repo_snapshot_url"          env:"MAVEN_REPO_SNAPSHOT_URL"`
	MavenRepositorySnapshotUsername    string `json:"maven_repo_snapshot_username"     env:"MAVEN_REPO_SNAPSHOT_USERNAME"`
	MavenRepositorySnapshotPassword    string `json:"maven_repo_snapshot_password"     env:"MAVEN_REPO_SNAPSHOT_PASSWORD"`
	MavenRepositorySnapshotHeaderName  string `json:"maven_repo_snapshot_header_name"  env:"MAVEN_REPO_SNAPSHOT_HEADER_NAME"`
	MavenRepositorySnapshotHeaderValue string `json:"maven_repo_snapshot_header_value" env:"MAVEN_REPO_SNAPSHOT_HEADER_VALUE"`
	GPGSignPrivateKey                  string `json:"gpg_sign_private_key"             env:"MAVEN_GPG_SIGN_PRIVATEKEY"`
	GPGSignPassword                    string `json:"gpg_sign_password"                env:"MAVEN_GPG_SIGN_PASSWORD"`
	GPGSignKeyId                       string `json:"gpg_sign_key_id"                  env:"MAVEN_GPG_SIGN_KEYID"`
	CentralPublishingType              string `json:"central_publishing_type"          env:"MAVEN_CENTRAL_PUBLISHING_TYPE"`
	// SnapshotAlias is only set when the version is not configured
	SnapshotAlias string `json:"-"`
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name: "gradle-publish",
		Description: `This action publishes maven artifacts.

        **Publication**

        Artifacts are published from the maven bundle stored by gradle-build (<project>-<version>.bundle.zip in build/distributions, the publications in maven repository layout, e.g. created by publishing to a local file repository and zipping it) with HTTP PUT requests, so the published files are the ones covered by the release attestation and SBOM.
        The bundle is the publication: everything in it is published, nothing else. Releases publish the bundle signed by maven-bundle-sign (maven-release-bundle).
        Snapshots are not signed, cid renames their files to a unique snapshot version (<version>-<timestamp>-<build number>) and writes the version level maven-metadata.xml.
        Branch snapshots are also published as the moving branch version (main-SNAPSHOT next to main-<hash>-SNAPSHOT), unless MAVEN_VERSION is set.
        In multi-project builds only the bundle of the root project is used, it contains the publications of every subproject.
        Projects without a bundle are published with "gradle publish" (the project configures the repository from MAVEN_REPO_URL, MAVEN_REPO_USERNAME / MAVEN_REPO_PASSWORD or MAVEN_REPO_HEADER_NAME / MAVEN_REPO_HEADER_VALUE).

        Username and password are not required when publishing to GitHub Packages (https://maven.pkg.github.com/<owner>/<repository>), the job token (GITHUB_TOKEN) is used. Generated GitHub workflows grant the job packages: write when a repository url points to GitHub Packages.

        Repositories that authenticate via HTTP header instead of username/password (e.g. a GitLab package registry) can be configured using MAVEN_REPO_HEADER_NAME and MAVEN_REPO_HEADER_VALUE instead of MAVEN_REPO_USERNAME and MAVEN_REPO_PASSWORD.

        **Maven Central**

        Releases for the Maven Central Portal (a repository url on central.sonatype.com, e.g. MAVEN_REPO_RELEASE_URL=https://central.sonatype.com) are uploaded as one deployment with the Portal publisher API, using a Portal user token as username and password.
        The action waits for the validation, then the deployment is published manually in the Portal UI (MAVEN_CENTRAL_PUBLISHING_TYPE=USER_MANAGED, default) or automatically (AUTOMATIC). Every file must have a GPG signature.
        Snapshots use the Portal's snapshot repository, e.g. MAVEN_REPO_SNAPSHOT_URL=https://central.sonatype.com/repository/maven-snapshots/.

        **Release and snapshot repositories**

        Artifacts from git tags are published as releases, artifacts from branches are published as snapshots (version suffix -SNAPSHOT).
        To publish releases and snapshots to different maven repositories, set the MAVEN_REPO_RELEASE_* and MAVEN_REPO_SNAPSHOT_* variables.
        For their artifact type, the MAVEN_REPO_RELEASE_* and MAVEN_REPO_SNAPSHOT_* variables take precedence over the generic MAVEN_REPO_* variables, unset variables fall back to the generic MAVEN_REPO_* variables.

        **Signing**

        To sign the artifacts, MAVEN_GPG_SIGN_PRIVATEKEY and MAVEN_GPG_SIGN_PASSWORD must be set. Snapshots are never signed, gradle publish doesn't get the key for them.
        Bundles are signed by maven-bundle-sign with the same variables. MAVEN_GPG_SIGN_KEYID is only used by gradle publish.
        You can generate a private key using the gpg command line tools:

        gpg --full-generate-key
        // When asked for the key type, select RSA (sign only).
        // For the key size, select 4096.
        // For the expiration date, select 0 to make the key never expire.
        // The Key-ID will appear in the output, it will look something like this A1B2C3D4E5F6G7H8.
        // Use a strong password to protect the key, store it in the MAVEN_GPG_SIGN_PASSWORD secret.
        gpg --armor --export-secret-keys A1B2C3D4E5F6G7H8 | base64 -w0
        // Now store the secret key in the MAVEN_GPG_SIGN_PRIVATEKEY

        **Sigstore**

        Releases (git tags) on github.com / gitlab.com are signed keyless with Sigstore using the CI job's OIDC identity, every published file gets a <file>.sigstore.json bundle.
        Bundles are signed by maven-bundle-sign. For gradle publish, cid applies the sigstore-java gradle plugin (dev.sigstore.sign-base) to every project with maven-publish via an init script, projects that apply dev.sigstore.sign themselves keep their own configuration.
        The plugin resolves dev.sigstore:sigstore-java from the project repositories (e.g. mavenCentral()).
        Set CID_SIGSTORE_SIGN=false to disable it, signing records the repository and workflow in the public Rekor transparency log.
        `,
		Category: "publish",
		Scope:    actionsdk.ActionScopeModule,
		Rules: []actionsdk.ActionRule{
			{
				Type:       "cel",
				Expression: `MODULE_BUILD_SYSTEM == "gradle" && (getMapValue(ENV, "MAVEN_REPO_URL") != "" || getMapValue(ENV, "MAVEN_REPO_RELEASE_URL") != "" || getMapValue(ENV, "MAVEN_REPO_SNAPSHOT_URL") != "")`,
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: append([]actionsdk.ActionAccessEnv{
				{
					Name:        "WRAPPER_VERIFICATION",
					Description: "Enable verification of the gradle wrapper",
				},
				{
					Name:        "MAVEN_VERSION",
					Description: "Overwrites the version of the maven artifact to publish, defaults to the git tag or branch name.",
				},
				{
					Name:        "MAVEN_REPO_URL",
					Description: "The URL of the maven repository to publish to, used for releases and snapshots unless MAVEN_REPO_RELEASE_URL or MAVEN_REPO_SNAPSHOT_URL are set.",
					NetworkURL:  true,
				},
				{
					Name:        "MAVEN_REPO_USERNAME",
					Description: "The username to use for authentication with the maven repository.",
					Secret:      true,
				},
				{
					Name:        "MAVEN_REPO_PASSWORD",
					Description: "The password to use for authentication with the maven repository.",
					Secret:      true,
				},
				{
					Name:        "MAVEN_REPO_HEADER_NAME",
					Description: "The name of the HTTP header to use for authentication with the maven repository (e.g. Deploy-Token for a GitLab package registry), use this instead of MAVEN_REPO_USERNAME and MAVEN_REPO_PASSWORD.",
				},
				{
					Name:        "MAVEN_REPO_HEADER_VALUE",
					Description: "The value of the HTTP header to use for authentication with the maven repository.",
					Secret:      true,
				},
				{
					Name:        "MAVEN_REPO_RELEASE_URL",
					Description: "The URL of the maven repository to publish release artifacts to, takes precedence over MAVEN_REPO_URL for releases.",
					NetworkURL:  true,
				},
				{
					Name:        "MAVEN_REPO_RELEASE_USERNAME",
					Description: "The username to use for authentication with the maven repository for releases, takes precedence over MAVEN_REPO_USERNAME.",
					Secret:      true,
				},
				{
					Name:        "MAVEN_REPO_RELEASE_PASSWORD",
					Description: "The password to use for authentication with the maven repository for releases, takes precedence over MAVEN_REPO_PASSWORD.",
					Secret:      true,
				},
				{
					Name:        "MAVEN_REPO_RELEASE_HEADER_NAME",
					Description: "The name of the HTTP header to use for authentication with the maven repository for releases, takes precedence over MAVEN_REPO_HEADER_NAME.",
				},
				{
					Name:        "MAVEN_REPO_RELEASE_HEADER_VALUE",
					Description: "The value of the HTTP header to use for authentication with the maven repository for releases, takes precedence over MAVEN_REPO_HEADER_VALUE.",
					Secret:      true,
				},
				{
					Name:        "MAVEN_REPO_SNAPSHOT_URL",
					Description: "The URL of the maven repository to publish snapshot artifacts to, takes precedence over MAVEN_REPO_URL for snapshots.",
					NetworkURL:  true,
				},
				{
					Name:        "MAVEN_REPO_SNAPSHOT_USERNAME",
					Description: "The username to use for authentication with the maven repository for snapshots, takes precedence over MAVEN_REPO_USERNAME.",
					Secret:      true,
				},
				{
					Name:        "MAVEN_REPO_SNAPSHOT_PASSWORD",
					Description: "The password to use for authentication with the maven repository for snapshots, takes precedence over MAVEN_REPO_PASSWORD.",
					Secret:      true,
				},
				{
					Name:        "MAVEN_REPO_SNAPSHOT_HEADER_NAME",
					Description: "The name of the HTTP header to use for authentication with the maven repository for snapshots, takes precedence over MAVEN_REPO_HEADER_NAME.",
				},
				{
					Name:        "MAVEN_REPO_SNAPSHOT_HEADER_VALUE",
					Description: "The value of the HTTP header to use for authentication with the maven repository for snapshots, takes precedence over MAVEN_REPO_HEADER_VALUE.",
					Secret:      true,
				},
				{
					Name:        "MAVEN_GPG_SIGN_PRIVATEKEY",
					Description: "The ASCII-armored private key (base64 encoded).",
					Secret:      true,
				},
				{
					Name:        "MAVEN_GPG_SIGN_PASSWORD",
					Description: "The password for the private key.",
					Secret:      true,
				},
				{
					Name:        "MAVEN_GPG_SIGN_KEYID",
					Description: "The GPG key ID, only required when using sub keys.",
					Secret:      true,
				},
				{
					Name:        "MAVEN_CENTRAL_PUBLISHING_TYPE",
					Description: "USER_MANAGED (default, publish manually in the Portal UI) or AUTOMATIC, for releases uploaded to the Maven Central Portal.",
				},
				{
					Name:        common.SigstoreSignEnv,
					Description: "Set to false to disable keyless Sigstore signing of releases.",
				},
			}, append(common.GitHubPackagesEnv, common.SigstoreIDTokenAccessEnv...)...),
			IDTokens: common.SigstoreIDTokens,
			Executables: []actionsdk.ActionAccessExecutable{
				{
					Name:       "java",
					Constraint: ">= 21.0.0-0",
				},
			},
			Network: common.MergeActionAccessNetwork(gradlecommon.NetworkJvm, gradlecommon.NetworkGradle, gradlecommon.NetworkBuild, gradlecommon.NetworkPublish, common.NetworkSigstore),
		},
		Input: actionsdk.ActionInput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   common.ArtifactTypeMavenBundle,
					Format: common.ArtifactFormatZip,
				},
				{
					Type:   common.ArtifactTypeMavenReleaseBundle,
					Format: common.ArtifactFormatZip,
				},
			},
		},
	}
}

func (a Action) GetConfig(d *actionsdk.ModuleExecutionContextV1Response) (Config, error) {
	cfg := Config{}
	if err := common.ParseAndValidateConfig(d.Config.Config, d.Env, &cfg); err != nil {
		return cfg, err
	}

	if cfg.MavenVersion == "" {
		cfg.MavenVersion = gradlecommon.GetVersion(d.Env["NCI_COMMIT_REF_TYPE"], d.Env["NCI_COMMIT_REF_RELEASE"], d.Env["NCI_COMMIT_HASH_SHORT"])
		if publishSnapshotAlias {
			cfg.SnapshotAlias = gradlecommon.GetSnapshotAlias(d.Env["NCI_COMMIT_REF_TYPE"], d.Env["NCI_COMMIT_REF_RELEASE"])
		}
	}

	return cfg, nil
}

// repository returns the repository for the version type, unset specific settings fall back to MAVEN_REPO_*.
func (c Config) repository(snapshot bool) mavenrepo.Repository {
	generic := mavenrepo.Repository{URL: c.MavenRepositoryUrl, Username: c.MavenRepositoryUsername, Password: c.MavenRepositoryPassword, HeaderName: c.MavenRepositoryHeaderName, HeaderValue: c.MavenRepositoryHeaderValue}
	specific := mavenrepo.Repository{URL: c.MavenRepositoryReleaseUrl, Username: c.MavenRepositoryReleaseUsername, Password: c.MavenRepositoryReleasePassword, HeaderName: c.MavenRepositoryReleaseHeaderName, HeaderValue: c.MavenRepositoryReleaseHeaderValue}
	if snapshot {
		specific = mavenrepo.Repository{URL: c.MavenRepositorySnapshotUrl, Username: c.MavenRepositorySnapshotUsername, Password: c.MavenRepositorySnapshotPassword, HeaderName: c.MavenRepositorySnapshotHeaderName, HeaderValue: c.MavenRepositorySnapshotHeaderValue}
	}
	if specific.URL == "" {
		return generic
	}

	return mavenrepo.Repository{
		URL:         specific.URL,
		Username:    util.FirstNonEmpty([]string{specific.Username, generic.Username}),
		Password:    util.FirstNonEmpty([]string{specific.Password, generic.Password}),
		HeaderName:  util.FirstNonEmpty([]string{specific.HeaderName, generic.HeaderName}),
		HeaderValue: util.FirstNonEmpty([]string{specific.HeaderValue, generic.HeaderValue}),
	}
}

func (a Action) Execute() error {
	d, err := a.Sdk.ModuleExecutionContextV1()
	if err != nil {
		return err
	}
	cfg, err := a.GetConfig(d)
	if err != nil {
		return err
	}

	snapshot := mavenrepo.IsSnapshot(cfg.MavenVersion)
	repo := cfg.repository(snapshot)
	// github packages: job token, unless credentials are set (header auth replaces basic auth)
	if repo.HeaderName == "" {
		repo.Username, repo.Password = common.GitHubPackagesCredentials(repo.URL, repo.Username, repo.Password, d.Env)
	}
	if repo.URL == "" {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "no maven target repo configured, skipping publish"})
		return nil
	}

	// the central portal only takes release bundles
	central := mavenrepo.IsCentralPortal(repo.URL)
	if central && snapshot {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: "the maven central portal only accepts releases, use https://central.sonatype.com/repository/maven-snapshots/ for snapshots, skipping publish"})
		return nil
	}
	if central && !slices.Contains([]string{"", mavenrepo.CentralPublishingUserManaged, mavenrepo.CentralPublishingAutomatic}, cfg.CentralPublishingType) {
		return fmt.Errorf("invalid MAVEN_CENTRAL_PUBLISHING_TYPE %q, expected %s or %s", cfg.CentralPublishingType, mavenrepo.CentralPublishingUserManaged, mavenrepo.CentralPublishingAutomatic)
	}

	bundles, err := common.MavenBundles(a.Sdk, d.Module.Slug, common.ArtifactTypeMavenBundle)
	if err != nil {
		return err
	}
	if len(bundles) == 0 {
		if central {
			return fmt.Errorf("no maven bundle found, the maven central portal needs the bundle of gradle-build")
		}
		return a.publishWithGradle(d, cfg, repo)
	}

	// releases publish the bundle signed by maven-bundle-sign
	if !snapshot {
		if bundles, err = common.MavenBundles(a.Sdk, d.Module.Slug, common.ArtifactTypeMavenReleaseBundle); err != nil {
			return err
		}
		if len(bundles) == 0 {
			return fmt.Errorf("no signed maven bundle found, maven-bundle-sign must run before the publication of a release")
		}
	}

	return common.PublishMavenBundles(a.Sdk, bundles, common.MavenBundlePublishRequest{
		Version:               cfg.MavenVersion,
		Repository:            repo,
		SnapshotAlias:         cfg.SnapshotAlias,
		CentralPublishingType: cfg.CentralPublishingType,
	})
}

// publishWithGradle runs gradle publish for projects without a bundle, the project reads the repository from MAVEN_REPO_*.
func (a Action) publishWithGradle(d *actionsdk.ModuleExecutionContextV1Response, cfg Config, repo mavenrepo.Repository) error {
	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "no maven bundle found, publishing with the build tool"})
	if cfg.SnapshotAlias != "" {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "no maven bundle, not publishing the snapshot alias", Context: map[string]interface{}{"alias": cfg.SnapshotAlias}})
	}

	if cfg.WrapperVerification {
		if err := gradlecommon.VerifyGradleWrapper(d.Module.ModuleDir, d.Config); err != nil {
			return err
		}
	}
	gradleWrapper := actionsdk.JoinPath(d.Module.ModuleDir, "gradlew")
	if !a.Sdk.FileExistsV1(gradleWrapper) {
		return fmt.Errorf("gradle wrapper not found at %s", gradleWrapper)
	}
	gradleWrapperJar := actionsdk.JoinPath(d.Module.ModuleDir, "gradle", "wrapper", "gradle-wrapper.jar")
	if !a.Sdk.FileExistsV1(gradleWrapperJar) {
		return fmt.Errorf("gradle wrapper jar not found at %s", gradleWrapperJar)
	}
	gradleWrapperJar, err := gradlecommon.MirrorWrapper(a.Sdk, d.Config, gradleWrapperJar)
	if err != nil {
		return err
	}

	env := map[string]string{
		"MAVEN_REPO_URL":      repo.URL,
		"MAVEN_REPO_USERNAME": repo.Username,
		"MAVEN_REPO_PASSWORD": repo.Password,
	}
	if repo.HeaderName != "" {
		env["MAVEN_REPO_HEADER_NAME"] = repo.HeaderName
	}
	if repo.HeaderValue != "" {
		env["MAVEN_REPO_HEADER_VALUE"] = repo.HeaderValue
	}
	// snapshots don't get the signing key
	if !mavenrepo.IsSnapshot(cfg.MavenVersion) {
		if cfg.GPGSignKeyId != "" {
			env["ORG_GRADLE_PROJECT_signingKeyId"] = cfg.GPGSignKeyId
		}
		if cfg.GPGSignPrivateKey != "" {
			env["ORG_GRADLE_PROJECT_signingKey"] = cfg.GPGSignPrivateKey
		}
		if cfg.GPGSignPassword != "" {
			env["ORG_GRADLE_PROJECT_signingPassword"] = cfg.GPGSignPassword
		}
	}

	args := []string{
		fmt.Sprintf(`-Pversion=%q`, cfg.MavenVersion),
		`publish`,
		`--no-daemon`,
		`--warning-mode=all`,
		`--console=plain`,
		`--stacktrace`,
	}

	// keyless sigstore signing of releases
	if common.SigstoreSignRelease(d.Env) {
		sigstoreEnv := common.SigstoreJavaEnv(d.Env)
		if len(sigstoreEnv) == 0 {
			_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: "no OIDC ID token available, skipping sigstore signing"})
		} else {
			initScript := actionsdk.JoinPath(d.Config.TempDir, "cid-sigstore.init.gradle")
			if err = a.Sdk.FileWriteV1(initScript, []byte(sigstoreInitScript)); err != nil {
				return fmt.Errorf("failed to write sigstore init script: %w", err)
			}
			args = append(args, fmt.Sprintf(`--init-script %q`, initScript))
			maps.Copy(env, sigstoreEnv)
		}
	}

	mirrorArgs, err := gradlecommon.MirrorArgs(a.Sdk, d.Config)
	if err != nil {
		return err
	}
	args = append(args, mirrorArgs...)

	cmdResult, err := a.Sdk.ExecuteCommandV1(actionsdk.ExecuteCommandV1Request{
		Command: gradlecommon.GradleWrapperCommand(strings.Join(args, " "), gradleWrapperJar),
		WorkDir: d.Module.ModuleDir,
		Env:     env,
	})
	if err != nil {
		return err
	} else if cmdResult.Code != 0 {
		return fmt.Errorf("gradle publish failed, exit code %d", cmdResult.Code)
	}

	return nil
}
