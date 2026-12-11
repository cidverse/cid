package semgrepscan

import (
	_ "embed"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/core/catalog"
	"github.com/cidverse/cid/pkg/core/rules"
	"github.com/cidverse/repoanalyzer/analyzerapi"

	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSemgrepScan(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ProjectExecutionContextV1").Return(common.TestProjectData(), nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `semgrep ci --config "p/ci" --text --sarif-output="/my-project/.tmp/semgrep.sarif.json" --metrics=off --disable-version-check --exclude=.dist --exclude=.tmp --suppress-errors`,
		WorkDir: "/my-project",
		Env: map[string]string{
			"SEMGREP_APP_TOKEN": "",
		},
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)
	sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{
		File:          "/my-project/.tmp/semgrep.sarif.json",
		Type:          "report",
		Format:        "sarif",
		FormatVersion: "2.1.0",
	}).Return("", "", nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestSemgrepScanCustomRules(t *testing.T) {
	sdk := common.TestSetup(t)
	data := common.TestProjectData()
	data.Env["SEMGREP_RULES"] = "p/golang  p/secrets"
	sdk.On("ProjectExecutionContextV1").Return(data, nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `semgrep ci --config "p/golang" --config "p/secrets" --text --sarif-output="/my-project/.tmp/semgrep.sarif.json" --metrics=off --disable-version-check --exclude=.dist --exclude=.tmp --suppress-errors`,
		WorkDir: "/my-project",
		Env: map[string]string{
			"SEMGREP_APP_TOKEN": "",
		},
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)
	sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{
		File:          "/my-project/.tmp/semgrep.sarif.json",
		Type:          "report",
		Format:        "sarif",
		FormatVersion: "2.1.0",
	}).Return("", "", nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestSemgrepScanAppToken(t *testing.T) {
	sdk := common.TestSetup(t)
	data := common.TestProjectData()
	data.Env["SEMGREP_APP_TOKEN"] = "token"
	sdk.On("ProjectExecutionContextV1").Return(data, nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `semgrep ci --text --sarif-output="/my-project/.tmp/semgrep.sarif.json" --metrics=off --disable-version-check --exclude=.dist --exclude=.tmp --suppress-errors`,
		WorkDir: "/my-project",
		Env: map[string]string{
			"SEMGREP_APP_TOKEN": "token",
		},
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)
	sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{
		File:          "/my-project/.tmp/semgrep.sarif.json",
		Type:          "report",
		Format:        "sarif",
		FormatVersion: "2.1.0",
	}).Return("", "", nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestMetadataSkipsSiteOnlyProjects(t *testing.T) {
	rule := catalog.WorkflowRule{
		Type:       catalog.WorkflowExpressionCEL,
		Expression: Action{}.Metadata().Rules[0].Expression,
	}
	matches := func(modules ...*analyzerapi.ProjectModule) bool {
		return rules.EvaluateRule(rule, rules.GetProjectRuleContext(map[string]string{"NCI_COMMIT_REF_TYPE": "branch"}, modules))
	}

	assert.False(t, matches())
	assert.False(t, matches(&analyzerapi.ProjectModule{BuildSystem: "rspress", Role: analyzerapi.ModuleRoleSite}))
	assert.False(t, matches(&analyzerapi.ProjectModule{ConfigType: "renovate"}))
	assert.True(t, matches(&analyzerapi.ProjectModule{BuildSystem: "gomod"}))
	assert.True(t, matches(
		&analyzerapi.ProjectModule{BuildSystem: "rspress", Role: analyzerapi.ModuleRoleSite},
		&analyzerapi.ProjectModule{BuildSystem: "gomod", Role: analyzerapi.ModuleRoleApplication},
	))
}
