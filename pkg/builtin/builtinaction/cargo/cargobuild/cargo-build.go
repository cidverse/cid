package cargobuild

import (
	"fmt"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/cargo/cargocommon"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/formats/cargotoml"
)

const URI = "builtin://actions/cargo-build"

type Action struct {
	Sdk actionsdk.SDKClient
}

type Config struct {
	CargoVersion string `json:"cargo_version"        env:"CARGO_VERSION"`
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name:        "cargo-build",
		Description: "Builds a Rust project using cargo.",
		Category:    "build",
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
			},
			Network: cargocommon.Network,
		},
		Output: actionsdk.ActionOutput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type: "binary",
				},
				{
					Type: "crate",
				},
			},
		},
	}
}

func (a Action) GetConfig(d *actionsdk.ModuleExecutionContextV1Response) (Config, error) {
	cfg := Config{}
	if cfg.CargoVersion == "" {
		cfg.CargoVersion = cargocommon.GetVersion(d.Env["NCI_COMMIT_REF_TYPE"], d.Env["NCI_COMMIT_REF_RELEASE"], d.Env["NCI_COMMIT_HASH_SHORT"])
	}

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
	cfg, err := a.GetConfig(d)
	if err != nil {
		return err
	}

	// read cargo package
	cargoTomlFile := actionsdk.JoinPath(d.Module.ModuleDir, "Cargo.toml")
	cargoBytes, err := a.Sdk.FileReadV1(cargoTomlFile)
	if err != nil {
		return fmt.Errorf("error reading cargo.toml: %v", err)
	}

	mainExists := a.Sdk.FileExistsV1(actionsdk.JoinPath(d.Module.ModuleDir, "src", "main.rs"))
	libExists := a.Sdk.FileExistsV1(actionsdk.JoinPath(d.Module.ModuleDir, "src", "lib.rs"))
	targetDir := cargocommon.TargetDir(d.Module.ModuleDir)

	// TD-003: patch version in Cargo.toml due to cargo limitations
	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "patching cargo.toml version", Context: map[string]interface{}{"version": cfg.CargoVersion}})
	patchedCargoBytes, err := cargotoml.PatchVersion([]byte(cargoBytes), cfg.CargoVersion)
	if err != nil {
		return err
	}
	err = a.Sdk.FileWriteV1(cargoTomlFile, patchedCargoBytes)
	if err != nil {
		return fmt.Errorf("error writing patched cargo.toml: %v", err)
	}

	// parse cargo package
	packageConfig, err := cargotoml.ReadBytes(patchedCargoBytes)
	if err != nil {
		return fmt.Errorf("error parsing cargo.toml: %v", err)
	}

	// registry mirror
	mirrorArgs, err := cargocommon.MirrorArgs(a.Sdk, d.Config)
	if err != nil {
		return err
	}

	// build (executable)
	if mainExists {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "main.rs found, building executable"})

		cmdResult, err := a.Sdk.ExecuteCommandV1(actionsdk.ExecuteCommandV1Request{
			Command: fmt.Sprintf(`cargo build%s --release -vv --target-dir %q`, mirrorArgs, targetDir),
			WorkDir: d.Module.ModuleDir,
		})
		if err != nil {
			return err
		} else if cmdResult.Code != 0 {
			return fmt.Errorf("cargo build failed, exit code %d", cmdResult.Code)
		}

		_, _, err = a.Sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{
			File:   actionsdk.JoinPath(targetDir, "release", packageConfig.Package.Name),
			Module: d.Module.Slug,
			Type:   "binary",
		})
		if err != nil {
			return err
		}
	}

	// build (crate)
	if libExists {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "lib.rs found, building crate"})

		cmdResult, err := a.Sdk.ExecuteCommandV1(actionsdk.ExecuteCommandV1Request{
			Command: fmt.Sprintf(`cargo package%s --allow-dirty -vv --target-dir %q`, mirrorArgs, targetDir),
			WorkDir: d.Module.ModuleDir,
		})
		if err != nil {
			return err
		} else if cmdResult.Code != 0 {
			return fmt.Errorf("cargo package failed, exit code %d", cmdResult.Code)
		}

		_, _, err = a.Sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{
			File:   actionsdk.JoinPath(targetDir, "package", fmt.Sprintf("%s-%s.crate", packageConfig.Package.Name, packageConfig.Package.Version)),
			Module: d.Module.Slug,
			Type:   "crate",
		})
		if err != nil {
			return err
		}
	}

	return nil
}
