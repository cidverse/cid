package upxoptimize

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
)

const URI = "builtin://actions/upx-optimize"

// supportedPlatforms are the <goos>_<goarch> targets upx packs reliably (no darwin: packed binaries break code signing)
var supportedPlatforms = []string{
	"linux_386",
	"linux_amd64",
	"linux_arm",
	"linux_arm64",
	"linux_mips",
	"linux_mipsle",
	"linux_ppc64le",
	"windows_386",
	"windows_amd64",
}

type Action struct {
	Sdk actionsdk.SDKClient
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name:        "upx-optimize",
		Description: "Compresses the module's Go binaries with upx (--best --lzma), replacing the original binary artifacts.",
		Category:    "build",
		Scope:       actionsdk.ActionScopeModule,
		Rules: []actionsdk.ActionRule{
			{
				Type:       "cel",
				Expression: `MODULE_BUILD_SYSTEM == "gomod" && ` + common.ModuleRoleExpression(common.BinaryRoles),
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: []actionsdk.ActionAccessEnv{},
			Executables: []actionsdk.ActionAccessExecutable{
				{
					Name:       "upx",
					Constraint: ">= 4.2.4",
				},
			},
			Network: []actionsdk.ActionAccessNetwork{},
		},
		Input: actionsdk.ActionInput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   "binary",
					Format: "go",
				},
			},
		},
		Output: actionsdk.ActionOutput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   "binary",
					Format: "go",
				},
			},
		},
	}
}

func (a Action) Execute() (err error) {
	// query action data
	d, err := a.Sdk.ModuleExecutionContextV1()
	if err != nil {
		return err
	}

	artifacts, err := a.Sdk.ArtifactListV1(actionsdk.ArtifactListRequest{Query: fmt.Sprintf(`module == %q && artifact_type == "binary" && format == "go"`, d.Module.Slug)})
	if err != nil {
		return err
	}
	if len(artifacts) == 0 {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "no go binaries found, skipping upx compression"})
		return nil
	}

	for _, artifact := range artifacts {
		if !IsSupported(artifact.Name) {
			_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "upx does not support the target platform, skipping binary", Context: map[string]interface{}{"binary": artifact.Name}})
			continue
		}

		// restore at the originally uploaded path, so the upload below keeps the artifact id and replaces the original
		file, ok := uploadedFile(artifact)
		if !ok {
			return fmt.Errorf("failed to determine the uploaded file of artifact %s", artifact.ArtifactID)
		}
		if _, err = a.Sdk.ArtifactDownloadV1(actionsdk.ArtifactDownloadRequest{ID: artifact.ArtifactID, TargetFile: file}); err != nil {
			return fmt.Errorf("failed to retrieve artifact %s: %w", artifact.ArtifactID, err)
		}

		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "compressing binary", Context: map[string]interface{}{"binary": artifact.Name}})
		cmdResult, cmdErr := a.Sdk.ExecuteCommandV1(actionsdk.ExecuteCommandV1Request{
			Command: fmt.Sprintf("upx --best --lzma --no-progress %q", file),
			WorkDir: d.Module.ModuleDir,
		})
		if cmdErr != nil {
			return cmdErr
		} else if cmdResult.Code != 0 {
			return fmt.Errorf("upx compression of %s failed, exit code %d", artifact.Name, cmdResult.Code)
		}

		_, _, err = a.Sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{
			File:          file,
			Module:        artifact.Module,
			Type:          artifact.Type,
			Format:        artifact.Format,
			FormatVersion: artifact.FormatVersion,
		})
		if err != nil {
			return fmt.Errorf("failed to store compressed binary %s: %w", artifact.Name, err)
		}
	}

	return nil
}

// IsSupported reports whether a go-build binary name (<goos>_<goarch>[.exe]) targets a platform upx supports
func IsSupported(name string) bool {
	return slices.Contains(supportedPlatforms, strings.TrimSuffix(name, ".exe"))
}

// uploadedFile returns the file path of the original upload, the last segment of the id <module>|<type>|<file>
func uploadedFile(artifact *actionsdk.Artifact) (string, bool) {
	parts := strings.SplitN(artifact.ArtifactID, "|", 3)
	if len(parts) != 3 || parts[2] == "" {
		return "", false
	}
	return parts[2], true
}
