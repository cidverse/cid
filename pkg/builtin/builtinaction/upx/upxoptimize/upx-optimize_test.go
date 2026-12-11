package upxoptimize

import (
	"testing"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/golang/gocommon"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/core/catalog"
	"github.com/cidverse/cid/pkg/core/rules"
	"github.com/cidverse/repoanalyzer/analyzerapi"
	"github.com/stretchr/testify/assert"
)

const query = `module == "github-com-cidverse-my-project" && artifact_type == "binary" && format == "go"`

func TestUPXOptimize(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gocommon.ModuleTestData(), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: query}).Return([]*actionsdk.Artifact{
		{ArtifactID: "github-com-cidverse-my-project|binary|/my-project/.tmp/linux_amd64", Module: "github-com-cidverse-my-project", Name: "linux_amd64", Type: "binary", Format: "go"},
		{ArtifactID: "github-com-cidverse-my-project|binary|/my-project/.tmp/windows_amd64.exe", Module: "github-com-cidverse-my-project", Name: "windows_amd64.exe", Type: "binary", Format: "go"},
		{ArtifactID: "github-com-cidverse-my-project|binary|/my-project/.tmp/darwin_arm64", Module: "github-com-cidverse-my-project", Name: "darwin_arm64", Type: "binary", Format: "go"},
	}, nil)

	for _, name := range []string{"linux_amd64", "windows_amd64.exe"} {
		file := "/my-project/.tmp/" + name
		sdk.On("ArtifactDownloadV1", actionsdk.ArtifactDownloadRequest{ID: "github-com-cidverse-my-project|binary|" + file, TargetFile: file}).Return(&actionsdk.ArtifactDownloadResult{Path: file}, nil)
		sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
			Command: `upx --best --lzma --no-progress "` + file + `"`,
			WorkDir: "/my-project",
		}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)
		sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{
			File:   file,
			Module: "github-com-cidverse-my-project",
			Type:   "binary",
			Format: "go",
		}).Return("", "", nil)
	}

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
	sdk.AssertNumberOfCalls(t, "ExecuteCommandV1", 2)
}

func TestUPXOptimizeWithoutBinaries(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gocommon.ModuleTestData(), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: query}).Return([]*actionsdk.Artifact{}, nil)

	action := Action{Sdk: sdk}
	assert.NoError(t, action.Execute())
	sdk.AssertNotCalled(t, "ExecuteCommandV1")
}

func TestIsSupported(t *testing.T) {
	assert.True(t, IsSupported("linux_amd64"))
	assert.True(t, IsSupported("linux_arm64"))
	assert.True(t, IsSupported("windows_amd64.exe"))
	assert.False(t, IsSupported("darwin_arm64"))
	assert.False(t, IsSupported("darwin_amd64"))
	assert.False(t, IsSupported("windows_arm64.exe"))
	assert.False(t, IsSupported("freebsd_amd64"))
}

func TestMetadataOnlyRunsForGoApplications(t *testing.T) {
	rule := catalog.WorkflowRule{
		Type:       catalog.WorkflowExpressionCEL,
		Expression: Action{}.Metadata().Rules[0].Expression,
	}
	matches := func(module *analyzerapi.ProjectModule) bool {
		return rules.EvaluateRule(rule, rules.GetModuleRuleContext(map[string]string{}, module))
	}

	assert.True(t, matches(&analyzerapi.ProjectModule{BuildSystem: "gomod", Role: analyzerapi.ModuleRoleApplication}))
	assert.False(t, matches(&analyzerapi.ProjectModule{BuildSystem: "gomod", Role: analyzerapi.ModuleRoleLibrary}))
	assert.False(t, matches(&analyzerapi.ProjectModule{BuildSystem: "cargo", Role: analyzerapi.ModuleRoleApplication}))
}
