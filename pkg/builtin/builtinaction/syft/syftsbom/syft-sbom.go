package syftsbom

import (
	"fmt"
	"strings"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
)

const URI = "builtin://actions/syft-sbom"

// BuildSystems are the module build systems syft-sbom generates SBOMs for.
var BuildSystems = []string{"gomod", "gradle", "maven", "npm", "cargo", "pyproject-poetry", "pyproject-uv", "dotnet"}

// RuleExpression selects the modules syft-sbom and sbom-merge run for
func RuleExpression() string {
	quoted := make([]string, len(BuildSystems))
	for i, bs := range BuildSystems {
		quoted[i] = fmt.Sprintf("%q", bs)
	}
	return `MODULE_BUILD_SYSTEM in [` + strings.Join(quoted, ", ") + `] && ` + common.ModuleRoleExpression(common.SBOMRoles)
}

type Action struct {
	Sdk actionsdk.SDKClient
}

type Config struct {
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name:        "syft-sbom",
		Description: `Generates a software bill of materials for the module using syft, in syft's own format: input of the cid SBOM (sbom-merge).`,
		Category:    "sbom",
		Scope:       actionsdk.ActionScopeModule,
		Rules: []actionsdk.ActionRule{
			{
				Type:       "cel",
				Expression: RuleExpression(),
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: []actionsdk.ActionAccessEnv{},
			Executables: []actionsdk.ActionAccessExecutable{
				{
					Name:       "syft",
					Constraint: ">= 1.46.0",
				},
			},
			// directory scans are offline by default (no remote license / parent pom lookups), update check is disabled
			Network: []actionsdk.ActionAccessNetwork{},
		},
		Output: actionsdk.ActionOutput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   common.SBOMArtifactType,
					Format: common.SBOMFormatSyftJSON,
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
	// query action data
	d, err := a.Sdk.ModuleExecutionContextV1()
	if err != nil {
		return err
	}

	// parse config
	_, err = a.GetConfig(d)
	if err != nil {
		return err
	}

	// syft's own format keeps everything syft knows (its CycloneDX encoder drops metadata, e.g. the commit a GitHub Action
	// is pinned to); sbom-merge turns it into the released cid SBOM, it is no release asset itself
	syftFile := actionsdk.JoinPath(d.Config.TempDir, fmt.Sprintf("syft-%s.syft.json", d.Module.Slug))

	// generate
	opts := []string{
		"syft", "scan", "dir:.",
		fmt.Sprintf("--source-name %q", d.Module.Name),
		// cid's own artifact / temp dirs: syft's sbom cataloger would otherwise ingest earlier SBOM outputs
		fmt.Sprintf("--exclude %q", "./.dist/**"),
		fmt.Sprintf("--exclude %q", "./.tmp/**"),
	}
	if d.Env["NCI_COMMIT_REF_TYPE"] == "tag" && d.Env["NCI_COMMIT_REF_RELEASE"] != "" {
		opts = append(opts, fmt.Sprintf("--source-version %q", d.Env["NCI_COMMIT_REF_RELEASE"]))
	}
	opts = append(opts, fmt.Sprintf("--output %q", "syft-json="+syftFile))
	cmdResult, err := a.Sdk.ExecuteCommandV1(actionsdk.ExecuteCommandV1Request{
		Command: strings.Join(opts, " "),
		WorkDir: d.Module.ModuleDir,
		Env: map[string]string{
			"SYFT_CHECK_FOR_APP_UPDATE": "false",
		},
	})
	if err != nil {
		return err
	} else if cmdResult.Code != 0 {
		return fmt.Errorf("syft sbom generation failed, exit code %d", cmdResult.Code)
	}

	// store sbom
	syftContent, err := a.Sdk.FileReadV1(syftFile)
	if err != nil {
		return fmt.Errorf("failed to read sbom %s: %w", syftFile, err)
	}
	syftVersion, ok := common.DetectSyftJSON([]byte(syftContent))
	if !ok {
		return fmt.Errorf("syft output %s is not a valid syft-json document", syftFile)
	}
	_, _, err = a.Sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{
		File:          syftFile,
		Module:        d.Module.Slug,
		Type:          common.SBOMArtifactType,
		Format:        common.SBOMFormatSyftJSON,
		FormatVersion: syftVersion,
	})
	return err
}
