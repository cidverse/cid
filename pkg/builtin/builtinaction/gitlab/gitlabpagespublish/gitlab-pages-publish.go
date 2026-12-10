package gitlabpagespublish

import (
	"fmt"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
)

const URI = "builtin://actions/gitlab-pages-publish"

// ArtifactFile is extracted next to itself, the workflow template publishes .dist/<step>/pages/tar/public
const ArtifactFile = "public.tar"

type Action struct {
	Sdk actionsdk.SDKClient
}

type Config struct {
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name:        "gitlab-pages-publish",
		Description: "Deploys the static site to GitLab Pages (GitLab deploys the job artifacts of the pages job).",
		Category:    "publish",
		Scope:       actionsdk.ActionScopeProject,
		Links: map[string]string{
			"docs": "https://docs.gitlab.com/user/project/pages/",
		},
		Rules: []actionsdk.ActionRule{
			{
				Type:       "cel",
				Expression: common.PagesRuleExpression("gitlab"),
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: []actionsdk.ActionAccessEnv{
				common.PagesModuleAccessEnv,
			},
			Resources: []actionsdk.ActionAccessResource{
				actionsdk.ResourcePages,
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
	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "preparing gitlab pages directory", Context: map[string]interface{}{"module": site.Module, "artifact": site.ArtifactID}})

	// store and extract the site into the job artifacts, gitlab deploys the extracted directory
	archiveFile := actionsdk.JoinPath(d.Config.TempDir, ArtifactFile)
	if _, err = a.Sdk.ArtifactDownloadV1(actionsdk.ArtifactDownloadRequest{ID: site.ArtifactID, TargetFile: archiveFile}); err != nil {
		return fmt.Errorf("failed to load artifact with id %s: %w", site.ArtifactID, err)
	}
	_, _, err = a.Sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{
		File:        archiveFile,
		Module:      site.Module,
		Type:        common.ArtifactTypePages,
		Format:      "tar",
		ExtractFile: true,
	})
	return err
}
