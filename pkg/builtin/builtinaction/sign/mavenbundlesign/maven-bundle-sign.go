package mavenbundlesign

import (
	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
)

const URI = "builtin://actions/maven-bundle-sign"

type Action struct {
	Sdk actionsdk.SDKClient
}

type Config struct {
	GPGSignPrivateKey string `json:"gpg_sign_private_key" env:"MAVEN_GPG_SIGN_PRIVATEKEY"`
	GPGSignPassword   string `json:"gpg_sign_password"    env:"MAVEN_GPG_SIGN_PASSWORD"`
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name: "maven-bundle-sign",
		Description: `Signs the maven bundles of a release and stores them as maven-release-bundle.

        The bundles stored by gradle-build / maven-build (maven-bundle) get a signature for every published file: <file>.asc with MAVEN_GPG_SIGN_PRIVATEKEY / MAVEN_GPG_SIGN_PASSWORD, <file>.sigstore.json keyless with the CI job's OIDC identity on github.com / gitlab.com (CID_SIGSTORE_SIGN=false disables it).
        Signatures already in a bundle are kept, all checksums are replaced. The signed bundle is a release asset, gradle-publish uploads it to the maven repository, or it can be uploaded manually, e.g. to Maven Central.
        Bundles with a snapshot publication are not signed.
        `,
		Category: "publish",
		Scope:    actionsdk.ActionScopeModule,
		Rules: []actionsdk.ActionRule{
			{
				Type:       "cel",
				Expression: `MODULE_BUILD_SYSTEM == "gradle" || MODULE_BUILD_SYSTEM == "maven"`,
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: append([]actionsdk.ActionAccessEnv{
				{
					Name:        "MAVEN_GPG_SIGN_PRIVATEKEY",
					Description: "The ASCII-armored private key (base64 encoded), no GPG signatures when not set.",
					Secret:      true,
				},
				{
					Name:        "MAVEN_GPG_SIGN_PASSWORD",
					Description: "The password for the private key.",
					Secret:      true,
				},
				{
					Name:        common.SigstoreSignEnv,
					Description: "Set to false to disable keyless Sigstore signing.",
				},
			}, common.SigstoreIDTokenAccessEnv...),
			IDTokens: common.SigstoreIDTokens,
			Network:  common.NetworkSigstore,
		},
		Input: actionsdk.ActionInput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   common.ArtifactTypeMavenBundle,
					Format: common.ArtifactFormatZip,
				},
			},
		},
		Output: actionsdk.ActionOutput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   common.ArtifactTypeMavenReleaseBundle,
					Format: common.ArtifactFormatZip,
				},
			},
		},
	}
}

func (a Action) Execute() (err error) {
	d, err := a.Sdk.ModuleExecutionContextV1()
	if err != nil {
		return err
	}

	cfg := Config{}
	if err = common.ParseAndValidateConfig(d.Config.Config, d.Env, &cfg); err != nil {
		return err
	}

	bundles, err := common.MavenBundles(a.Sdk, d.Module.Slug, common.ArtifactTypeMavenBundle)
	if err != nil {
		return err
	}
	if len(bundles) == 0 {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "no maven bundle found, nothing to sign"})
		return nil
	}

	return common.SignMavenBundles(a.Sdk, d, bundles, common.MavenBundleSignRequest{
		GPGPrivateKey: cfg.GPGSignPrivateKey,
		GPGPassword:   cfg.GPGSignPassword,
		Sigstore:      common.SigstoreSignRelease(d.Env),
	})
}
