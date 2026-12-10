package cargocommon

import (
	"fmt"
	"strings"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/registrymirror"
)

func TestModuleData() *actionsdk.ModuleExecutionContextV1Response {
	return &actionsdk.ModuleExecutionContextV1Response{
		Module: &actionsdk.ProjectModule{
			ProjectDir:        "/my-project",
			ModuleDir:         "/my-project",
			Discovery:         []actionsdk.ProjectModuleDiscovery{{File: "/my-project/Cargo.toml"}},
			Name:              "my-package",
			Slug:              "my-package",
			BuildSystem:       "cargo",
			BuildSystemSyntax: "default",
			Language:          map[string]string{},
			Submodules:        nil,
		},
		Config: &actionsdk.ConfigV1Response{
			Debug:       false,
			Log:         map[string]string{},
			ArtifactDir: ".dist",
			TempDir:     ".tmp",
		},
		Env: map[string]string{
			"NCI_COMMIT_REF_TYPE":    "tag",
			"NCI_COMMIT_REF_RELEASE": "2.0.0",
			"NCI_COMMIT_HASH_SHORT":  "1234567",
		},
	}
}

func GetVersion(refType string, refName string, shortHash string) string {
	if refType == "tag" {
		return strings.TrimPrefix(refName, "v")
	}

	return "0.0.0+" + shortHash
}

// Network is read-only access to the hosts required to resolve and download crates (sparse index + downloads).
// Publishing (PUT crates.io/api/v1/crates/new) is denied, build / test steps must not use a CARGO_REGISTRY_TOKEN.
var Network = []actionsdk.ActionAccessNetwork{
	{Host: "crates.io:443", HTTPRules: actionsdk.HTTPReadOnly(), Registry: actionsdk.RegistryCargo},
	{Host: "index.crates.io:443", HTTPRules: actionsdk.HTTPReadOnly(), Registry: actionsdk.RegistryCargo},
	{Host: "static.crates.io:443", HTTPRules: actionsdk.HTTPReadOnly("/crates/**"), Registry: actionsdk.RegistryCargo},
}

// TargetDir returns the module-local target directory, used to keep artifact paths predictable for workspace members
func TargetDir(moduleDir string) string {
	return actionsdk.JoinPath(moduleDir, "target")
}

// MirrorArgs returns the cargo args for the registry mirror (leading space), empty without mirror
func MirrorArgs(sdk actionsdk.SDKClient, cfg *actionsdk.ConfigV1Response) (string, error) {
	file, err := common.MirrorConfigFile(sdk, cfg, actionsdk.RegistryCargo, registrymirror.CargoConfigFile, registrymirror.CargoConfig)
	if err != nil || file == "" {
		return "", err
	}
	return fmt.Sprintf(" --config %q", file), nil
}
