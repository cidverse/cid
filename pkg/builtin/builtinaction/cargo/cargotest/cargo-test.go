package cargotest

import (
	_ "embed"
	"fmt"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/cargo/cargocommon"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
)

const URI = "builtin://actions/cargo-test"

//go:embed nextest.toml
var nextestBytes []byte

type Action struct {
	Sdk actionsdk.SDKClient
}

type Config struct {
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name:        "cargo-test",
		Description: "Tests a Rust project",
		Category:    "test",
		Scope:       actionsdk.ActionScopeModule,
		Rules: []actionsdk.ActionRule{
			{
				Type:       "cel",
				Expression: `MODULE_BUILD_SYSTEM == "cargo"`,
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: []actionsdk.ActionAccessEnv{},
			Executables: []actionsdk.ActionAccessExecutable{
				{
					Name: "cargo",
				},
				{
					Name: "cargo-nextest",
				},
			},
			Network: cargocommon.Network,
		},
		Output: actionsdk.ActionOutput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   "report",
					Format: "junit",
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

	// create ci config
	configFile := actionsdk.JoinPath(d.Config.TempDir, "nextest.toml")
	err = a.Sdk.FileWriteV1(configFile, nextestBytes)
	if err != nil {
		return fmt.Errorf("error writing nextest config %s: %w", configFile, err)
	}

	// registry mirror
	mirrorArgs, err := cargocommon.MirrorArgs(a.Sdk, d.Config)
	if err != nil {
		return err
	}

	// test
	targetDir := cargocommon.TargetDir(d.Module.ModuleDir)
	cmdResult, err := a.Sdk.ExecuteCommandV1(actionsdk.ExecuteCommandV1Request{
		Command: fmt.Sprintf(`cargo nextest run%s --profile=ci --tool-config-file ci:%s --target-dir %q`, mirrorArgs, configFile, targetDir),
		WorkDir: d.Module.ModuleDir,
	})
	if err != nil {
		return err
	} else if cmdResult.Code != 0 {
		return fmt.Errorf("cargo test failed, exit code %d", cmdResult.Code)
	}

	// junit report
	_, _, err = a.Sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{
		File:   actionsdk.JoinPath(targetDir, "nextest", "ci", "junit.xml"),
		Module: d.Module.Slug,
		Type:   "report",
		Format: "junit",
	})
	if err != nil {
		return err
	}

	return nil
}
