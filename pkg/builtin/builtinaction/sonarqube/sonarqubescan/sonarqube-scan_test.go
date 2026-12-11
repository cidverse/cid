package sonarqubescan

import (
	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/sonarqube/sonarqubecommon"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/core/catalog"
	"github.com/cidverse/cid/pkg/core/rules"
	"github.com/cidverse/repoanalyzer/analyzerapi"

	"os"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/assert"
)

func TestSonarqubeScanGoMod(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ProjectExecutionContextV1").Return(sonarqubecommon.TestModuleData(), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: `artifact_type == "report"`}).Return([]*actionsdk.Artifact{
		{
			BuildID:       "0",
			JobID:         "0",
			ArtifactID:    "root|report|test.sarif.json",
			Module:        "root",
			Type:          "report",
			Name:          "test.sarif.json",
			Format:        "sarif",
			FormatVersion: "2.1.0",
		},
		{
			BuildID:       "0",
			JobID:         "0",
			ArtifactID:    "root|report|coverage.out",
			Module:        "root",
			Type:          "report",
			Name:          "coverage.out",
			Format:        "go-coverage",
			FormatVersion: "out",
		},
		{
			BuildID:       "0",
			JobID:         "0",
			ArtifactID:    "root|report|coverage.json",
			Module:        "root",
			Type:          "report",
			Name:          "coverage.json",
			Format:        "go-coverage",
			FormatVersion: "json",
		},
	}, nil)
	sdk.On("ArtifactDownloadV1", actionsdk.ArtifactDownloadRequest{
		ID:         "root|report|test.sarif.json",
		TargetFile: "/my-project/.tmp/root-test.sarif.json",
	}).Return(nil, nil)
	sdk.On("ArtifactDownloadV1", actionsdk.ArtifactDownloadRequest{
		ID:         "root|report|coverage.out",
		TargetFile: "/my-project/.tmp/root-coverage.out",
	}).Return(nil, nil)
	sdk.On("ArtifactDownloadV1", actionsdk.ArtifactDownloadRequest{
		ID:         "root|report|coverage.json",
		TargetFile: "/my-project/.tmp/root-coverage.json",
	}).Return(nil, nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `sonar-scanner -X -D sonar.host.url=https://sonarcloud.local -D sonar.projectKey=my-project-key -D sonar.projectName=my-project-name -D sonar.sources=. -D sonar.organization=my-org -D sonar.sarifReportPaths=/my-project/.tmp/root-test.sarif.json -D sonar.go.coverage.reportPaths=/my-project/.tmp/root-coverage.out -D sonar.go.tests.reportPaths=/my-project/.tmp/root-coverage.json -D sonar.exclusions=**/.git/**,**/*_test.go,**/vendor/**,**/mocks/**,**/testdata/* -D sonar.test.inclusions=**/*_test.go -D sonar.test.exclusions=**/vendor/** -D sonar.branch.name="main"`,
		WorkDir: "/my-project",
		Env: map[string]string{
			"SONAR_SCANNER_OPTS": " ",
			"SONAR_TOKEN":        "my-token",
		},
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)

	httpmock.ActivateNonDefault(sonarqubecommon.ApiClient.GetClient())
	defer httpmock.DeactivateAndReset()
	httpmock.RegisterResponder("POST", "https://sonarcloud.local/api/projects/create?mainBranch=main&name=my-project-name&organization=my-org&project=my-project-key&visibility=public", httpmock.NewStringResponder(200, ``))
	httpmock.RegisterResponder("POST", "https://sonarcloud.local/api/project_branches/rename?name=main&project=my-project-key", httpmock.NewStringResponder(200, ``))

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
	os.Clearenv()
}

func TestMetadataSkipsSiteOnlyProjects(t *testing.T) {
	rule := catalog.WorkflowRule{
		Type:       catalog.WorkflowExpressionCEL,
		Expression: Action{}.Metadata().Rules[0].Expression,
	}
	matches := func(env map[string]string, modules ...*analyzerapi.ProjectModule) bool {
		return rules.EvaluateRule(rule, rules.GetProjectRuleContext(env, modules))
	}
	env := map[string]string{"NCI_COMMIT_REF_TYPE": "branch", "SONAR_TOKEN": "token"}

	assert.False(t, matches(env))
	assert.False(t, matches(env, &analyzerapi.ProjectModule{BuildSystem: "rspress", Role: analyzerapi.ModuleRoleSite}))
	assert.True(t, matches(env, &analyzerapi.ProjectModule{BuildSystem: "gomod", Role: analyzerapi.ModuleRoleApplication}))
	assert.True(t, matches(env,
		&analyzerapi.ProjectModule{BuildSystem: "rspress", Role: analyzerapi.ModuleRoleSite},
		&analyzerapi.ProjectModule{BuildSystem: "gomod", Role: analyzerapi.ModuleRoleApplication},
	))
	assert.False(t, matches(map[string]string{"NCI_COMMIT_REF_TYPE": "branch"}, &analyzerapi.ProjectModule{BuildSystem: "gomod", Role: analyzerapi.ModuleRoleApplication}), "no SONAR_TOKEN")
}
