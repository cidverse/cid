package githubpagespublish

import (
	"fmt"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
)

const URI = "builtin://actions/github-pages-publish"

// ArtifactFile is the file name actions/deploy-pages expects, the workflow template uploads .dist/<step>/pages/tar/artifact.tar
const ArtifactFile = "artifact.tar"

type Action struct {
	Sdk actionsdk.SDKClient
}

type Config struct {
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name:        "github-pages-publish",
		Description: "Deploys the static site to GitHub Pages (the deployment runs in the generated workflow via actions/deploy-pages).",
		Category:    "publish",
		Scope:       actionsdk.ActionScopeProject,
		Links: map[string]string{
			"docs": "https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages",
		},
		Rules: []actionsdk.ActionRule{
			{
				Type:       "cel",
				Expression: common.PagesRuleExpression("github"),
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: []actionsdk.ActionAccessEnv{
				common.PagesModuleAccessEnv,
			},
			Resources: []actionsdk.ActionAccessResource{
				actionsdk.ResourcePages,
			},
			Network: []actionsdk.ActionAccessNetwork{
				{Host: "*.actions.githubusercontent.com:443"}, // oidc token of actions/deploy-pages (host varies per runner)
			},
		},
		Input: common.PagesInput,
		Output: actionsdk.ActionOutput{
			Artifacts: []actionsdk.ActionArtifactType{
				{Type: common.ArtifactTypePages, Format: "tar"},
			},
		},
	}
}

func (a Action) GetConfig(d *actionsdk.ProjectExecutionContextV1Response) (Config, error) {
	cfg := Config{}

	if err := common.ParseAndValidateConfig(d.Config.Config, d.Env, &cfg); err != nil {
		return cfg, err
	}

	return cfg, nil
}

func (a Action) Execute() (err error) {
	d, err := a.Sdk.ProjectExecutionContextV1()
	if err != nil {
		return err
	}

	_, err = a.GetConfig(d)
	if err != nil {
		return err
	}

	site, err := common.PagesSourceArtifact(a.Sdk, d.Env)
	if err != nil {
		return err
	}
	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "preparing github pages artifact", Context: map[string]interface{}{"module": site.Module, "artifact": site.ArtifactID}})

	// the site tar is used as is, its entries are relative to the site root
	archiveFile := actionsdk.JoinPath(d.Config.TempDir, ArtifactFile)
	if _, err = a.Sdk.ArtifactDownloadV1(actionsdk.ArtifactDownloadRequest{ID: site.ArtifactID, TargetFile: archiveFile}); err != nil {
		return fmt.Errorf("failed to load artifact with id %s: %w", site.ArtifactID, err)
	}
	_, _, err = a.Sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{
		File:   archiveFile,
		Module: site.Module,
		Type:   common.ArtifactTypePages,
		Format: "tar",
	})
	return err
}
