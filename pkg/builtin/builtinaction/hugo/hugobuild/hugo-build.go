package hugobuild

import (
	"fmt"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
)

const URI = "builtin://actions/hugo-build"

// network is read-only access to the CDNs themes fetch assets from at build time (resources.GetRemote, e.g. hextra's flexsearch)
var network = []actionsdk.ActionAccessNetwork{
	{Host: "cdn.jsdelivr.net:443", HTTPRules: actionsdk.HTTPReadOnly("/npm/**", "/gh/**")},
}

// remoteURLPolicy replaces hugo's default security.http.urls: domain names only (no ip literals, localhost or userinfo).
// A custom policy disables hugo's dial-time check for non-public ips, which rejects the egress filter's synthetic addresses.
const remoteURLPolicy = `(?i)^https?://([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}(:\d+)?([/?#]|$)`

type Action struct {
	Sdk actionsdk.SDKClient
}

type Config struct {
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name:        "hugo-build",
		Description: "Builds a static site using hugo.",
		Category:    "build",
		Scope:       actionsdk.ActionScopeModule,
		Links: map[string]string{
			"project": "https://gohugo.io/",
		},
		Rules: []actionsdk.ActionRule{
			{
				Type:       "cel",
				Expression: `MODULE_BUILD_SYSTEM == "hugo"`,
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: common.SiteURLEnv,
			Executables: []actionsdk.ActionAccessExecutable{
				{
					Name: "hugo",
				},
			},
			Network: network,
		},
		Output: actionsdk.ActionOutput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   "docs",
					Format: "tar",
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

	return cfg, nil
}

func (a Action) Execute() (err error) {
	d, err := a.Sdk.ModuleExecutionContextV1()
	if err != nil {
		return err
	}

	_, err = a.GetConfig(d)
	if err != nil {
		return err
	}

	// build
	outDir := actionsdk.JoinPath(d.Config.TempDir, "hugo-public")
	command := fmt.Sprintf("hugo --gc --minify --source %q --destination %q", d.Module.ModuleDir, outDir)
	if baseURL := common.SiteURL(d.Env); baseURL != "" {
		command += fmt.Sprintf(" --baseURL %q", baseURL)
	}
	cmdResult, err := a.Sdk.ExecuteCommandV1(actionsdk.ExecuteCommandV1Request{
		Command: command,
		WorkDir: d.Module.ModuleDir,
		Env: map[string]string{
			"HUGO_SECURITY_HTTP_URLS": remoteURLPolicy,
		},
	})
	if err != nil {
		return err
	} else if cmdResult.Code != 0 {
		return fmt.Errorf("hugo build failed, exit code %d", cmdResult.Code)
	}

	// store the built site
	archiveFile := actionsdk.JoinPath(d.Config.TempDir, "hugo-public.tar")
	err = a.Sdk.TARCreateV1(outDir, archiveFile)
	if err != nil {
		return fmt.Errorf("failed to archive site output: %w", err)
	}
	_, _, err = a.Sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{
		File:   archiveFile,
		Module: d.Module.Slug,
		Type:   "docs",
		Format: "tar",
	})
	if err != nil {
		return err
	}

	return nil
}
