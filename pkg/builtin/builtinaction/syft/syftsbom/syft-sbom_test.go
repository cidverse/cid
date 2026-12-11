package syftsbom

import (
	"testing"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/maven/mavencommon"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/core/catalog"
	"github.com/cidverse/cid/pkg/core/rules"
	"github.com/cidverse/repoanalyzer/analyzerapi"
	"github.com/stretchr/testify/assert"
)

func TestSyftSBOM(t *testing.T) {
	sdk := common.TestSetup(t)
	ctx := mavencommon.MavenTestData(map[string]string{
		"NCI_COMMIT_REF_TYPE":    "tag",
		"NCI_COMMIT_REF_RELEASE": "1.0.0",
	}, false)
	sdk.On("ModuleExecutionContextV1").Return(ctx, nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `syft scan dir:. --source-name "my-module" --exclude "./.dist/**" --exclude "./.tmp/**" --source-version "1.0.0" --output "syft-json=/my-project/.tmp/syft-my-module.syft.json"`,
		WorkDir: "/my-project",
		Env:     map[string]string{"SYFT_CHECK_FOR_APP_UPDATE": "false"},
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)
	sdk.On("FileReadV1", "/my-project/.tmp/syft-my-module.syft.json").Return(`{"artifacts":[],"descriptor":{"name":"syft","version":"1.52.0"},"schema":{"version":"16.1.0"}}`, nil)
	sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{
		File:          "/my-project/.tmp/syft-my-module.syft.json",
		Module:        "my-module",
		Type:          "sbom",
		Format:        "syft-json",
		FormatVersion: "16.1.0",
	}).Return("", "", nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestRuleExpressionSkipsSitesAndTests(t *testing.T) {
	rule := catalog.WorkflowRule{Type: catalog.WorkflowExpressionCEL, Expression: RuleExpression()}
	matches := func(bs analyzerapi.ProjectBuildSystem, role analyzerapi.ModuleRole) bool {
		return rules.EvaluateRule(rule, rules.GetModuleRuleContext(map[string]string{}, &analyzerapi.ProjectModule{BuildSystem: bs, Role: role}))
	}

	assert.True(t, matches("npm", analyzerapi.ModuleRoleApplication))
	assert.True(t, matches("maven", analyzerapi.ModuleRoleLibrary))
	assert.False(t, matches("npm", analyzerapi.ModuleRoleSite))
	assert.False(t, matches("npm", analyzerapi.ModuleRoleTest))
	assert.False(t, matches("helm", analyzerapi.ModuleRoleApplication))
}
