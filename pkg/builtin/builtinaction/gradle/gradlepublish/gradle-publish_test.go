package gradlepublish

import (
	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/gradle/gradlecommon"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/core/catalog"
	"github.com/cidverse/cid/pkg/core/rules"
	"github.com/cidverse/repoanalyzer/analyzerapi"

	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// bundleQuery lists the maven bundles of the test module, releases without a bundle are published with gradle
var bundleQuery = actionsdk.ArtifactListRequest{Query: `artifact_type == "maven-bundle" && module == "my-module"`}

func TestGradlePublish(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION": "false",
		"MAVEN_REPO_URL":       "http://localhost:9100/test",
		"MAVEN_REPO_USERNAME":  "admin",
		"MAVEN_REPO_PASSWORD":  "secret",
	}, false), nil)
	sdk.On("FileExistsV1", "/my-project/gradlew").Return(true)
	sdk.On("FileExistsV1", "/my-project/gradle/wrapper/gradle-wrapper.jar").Return(true)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{}, nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `java -Dorg.gradle.appname="gradlew" -classpath "/my-project/gradle/wrapper/gradle-wrapper.jar" org.gradle.wrapper.GradleWrapperMain -Pversion="1.0.0" publish --no-daemon --warning-mode=all --console=plain --stacktrace`,
		WorkDir: "/my-project",
		Env: map[string]string{
			"MAVEN_REPO_URL":      "http://localhost:9100/test",
			"MAVEN_REPO_USERNAME": "admin",
			"MAVEN_REPO_PASSWORD": "secret",
		},
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestGradlePublishReleaseRepository(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION":            "false",
		"MAVEN_REPO_URL":                  "http://localhost:9100/test",
		"MAVEN_REPO_HEADER_VALUE":         "generic-token",
		"MAVEN_REPO_RELEASE_URL":          "http://localhost:9101/releases",
		"MAVEN_REPO_RELEASE_HEADER_NAME":  "Deploy-Token",
		"MAVEN_REPO_RELEASE_HEADER_VALUE": "release-token",
	}, false), nil)
	sdk.On("FileExistsV1", "/my-project/gradlew").Return(true)
	sdk.On("FileExistsV1", "/my-project/gradle/wrapper/gradle-wrapper.jar").Return(true)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{}, nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `java -Dorg.gradle.appname="gradlew" -classpath "/my-project/gradle/wrapper/gradle-wrapper.jar" org.gradle.wrapper.GradleWrapperMain -Pversion="1.0.0" publish --no-daemon --warning-mode=all --console=plain --stacktrace`,
		WorkDir: "/my-project",
		Env: map[string]string{
			"MAVEN_REPO_URL":          "http://localhost:9101/releases",
			"MAVEN_REPO_USERNAME":     "",
			"MAVEN_REPO_PASSWORD":     "",
			"MAVEN_REPO_HEADER_NAME":  "Deploy-Token",
			"MAVEN_REPO_HEADER_VALUE": "release-token",
		},
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

// TestGradlePublishSnapshotRepository: snapshots without a bundle use gradle publish, without the signing key.
func TestGradlePublishSnapshotRepository(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION":             "false",
		"MAVEN_VERSION":                    "2.0.0-SNAPSHOT",
		"MAVEN_REPO_URL":                   "http://localhost:9100/test",
		"MAVEN_REPO_HEADER_VALUE":          "generic-token",
		"MAVEN_REPO_SNAPSHOT_URL":          "http://localhost:9101/snapshots",
		"MAVEN_REPO_SNAPSHOT_HEADER_NAME":  "Deploy-Token",
		"MAVEN_REPO_SNAPSHOT_HEADER_VALUE": "snapshot-token",
		"MAVEN_GPG_SIGN_PRIVATEKEY":        "key",
		"MAVEN_GPG_SIGN_PASSWORD":          "password",
	}, false), nil)
	sdk.On("FileExistsV1", "/my-project/gradlew").Return(true)
	sdk.On("FileExistsV1", "/my-project/gradle/wrapper/gradle-wrapper.jar").Return(true)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{}, nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `java -Dorg.gradle.appname="gradlew" -classpath "/my-project/gradle/wrapper/gradle-wrapper.jar" org.gradle.wrapper.GradleWrapperMain -Pversion="2.0.0-SNAPSHOT" publish --no-daemon --warning-mode=all --console=plain --stacktrace`,
		WorkDir: "/my-project",
		Env: map[string]string{
			"MAVEN_REPO_URL":          "http://localhost:9101/snapshots",
			"MAVEN_REPO_USERNAME":     "",
			"MAVEN_REPO_PASSWORD":     "",
			"MAVEN_REPO_HEADER_NAME":  "Deploy-Token",
			"MAVEN_REPO_HEADER_VALUE": "snapshot-token",
		},
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestGradlePublishNoRepoConfigured(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION":   "false",
		"MAVEN_VERSION":          "2.0.0-SNAPSHOT",
		"MAVEN_REPO_RELEASE_URL": "http://localhost:9101/releases",
	}, false), nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
	sdk.AssertNotCalled(t, "ExecuteCommandV1", mock.Anything)
}

func TestGradlePublishWithHeaderAuth(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION":    "false",
		"MAVEN_REPO_URL":          "https://gitlab.com/api/v4/groups/primelib/-/packages/maven",
		"MAVEN_REPO_HEADER_NAME":  "Deploy-Token",
		"MAVEN_REPO_HEADER_VALUE": "deploy-token-value",
	}, false), nil)
	sdk.On("FileExistsV1", "/my-project/gradlew").Return(true)
	sdk.On("FileExistsV1", "/my-project/gradle/wrapper/gradle-wrapper.jar").Return(true)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{}, nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `java -Dorg.gradle.appname="gradlew" -classpath "/my-project/gradle/wrapper/gradle-wrapper.jar" org.gradle.wrapper.GradleWrapperMain -Pversion="1.0.0" publish --no-daemon --warning-mode=all --console=plain --stacktrace`,
		WorkDir: "/my-project",
		Env: map[string]string{
			"MAVEN_REPO_URL":          "https://gitlab.com/api/v4/groups/primelib/-/packages/maven",
			"MAVEN_REPO_USERNAME":     "",
			"MAVEN_REPO_PASSWORD":     "",
			"MAVEN_REPO_HEADER_NAME":  "Deploy-Token",
			"MAVEN_REPO_HEADER_VALUE": "deploy-token-value",
		},
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestGradlePublishSigstoreGitHub(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION":           "false",
		"MAVEN_REPO_URL":                 "http://localhost:9100/test",
		"NCI_REPOSITORY_REMOTE":          "https://github.com/cidverse/cid.git",
		"ACTIONS_ID_TOKEN_REQUEST_URL":   "https://pipelines.actions.githubusercontent.com/token",
		"ACTIONS_ID_TOKEN_REQUEST_TOKEN": "request-token",
	}, false), nil)
	sdk.On("FileExistsV1", "/my-project/gradlew").Return(true)
	sdk.On("FileExistsV1", "/my-project/gradle/wrapper/gradle-wrapper.jar").Return(true)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{}, nil)
	sdk.On("FileWriteV1", "/my-project/.tmp/cid-sigstore.init.gradle", []byte(sigstoreInitScript)).Return(nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `java -Dorg.gradle.appname="gradlew" -classpath "/my-project/gradle/wrapper/gradle-wrapper.jar" org.gradle.wrapper.GradleWrapperMain -Pversion="1.0.0" publish --no-daemon --warning-mode=all --console=plain --stacktrace --init-script "/my-project/.tmp/cid-sigstore.init.gradle"`,
		WorkDir: "/my-project",
		Env: map[string]string{
			"MAVEN_REPO_URL":      "http://localhost:9100/test",
			"MAVEN_REPO_USERNAME": "",
			"MAVEN_REPO_PASSWORD": "",
			"GITHUB_ACTIONS":      "true",
		},
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestGradlePublishSigstoreSkipsSnapshots(t *testing.T) {
	sdk := common.TestSetup(t)
	data := gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION":  "false",
		"MAVEN_REPO_URL":        "http://localhost:9100/test",
		"NCI_REPOSITORY_REMOTE": "https://gitlab.com/cidverse/cid.git",
		"SIGSTORE_ID_TOKEN":     "gitlab-id-token",
	}, false)
	data.Env["NCI_COMMIT_REF_TYPE"] = "branch"
	data.Env["MAVEN_VERSION"] = "main-SNAPSHOT"
	sdk.On("ModuleExecutionContextV1").Return(data, nil)
	sdk.On("FileExistsV1", "/my-project/gradlew").Return(true)
	sdk.On("FileExistsV1", "/my-project/gradle/wrapper/gradle-wrapper.jar").Return(true)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{}, nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `java -Dorg.gradle.appname="gradlew" -classpath "/my-project/gradle/wrapper/gradle-wrapper.jar" org.gradle.wrapper.GradleWrapperMain -Pversion="main-SNAPSHOT" publish --no-daemon --warning-mode=all --console=plain --stacktrace`,
		WorkDir: "/my-project",
		Env: map[string]string{
			"MAVEN_REPO_URL":      "http://localhost:9100/test",
			"MAVEN_REPO_USERNAME": "",
			"MAVEN_REPO_PASSWORD": "",
		},
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
	sdk.AssertNotCalled(t, "FileWriteV1", mock.Anything, mock.Anything)
}

func TestGradlePublishRule(t *testing.T) {
	matches := func(bs analyzerapi.ProjectBuildSystem, env map[string]string) bool {
		ctx := rules.GetModuleRuleContext(env, &analyzerapi.ProjectModule{BuildSystem: bs})
		rule := Action{}.Metadata().Rules[0]
		return rules.EvaluateRule(catalog.WorkflowRule{Type: catalog.WorkflowExpressionCEL, Expression: rule.Expression}, ctx)
	}

	assert.True(t, matches("gradle", map[string]string{"MAVEN_REPO_SNAPSHOT_URL": "https://repo.example.com"}))
	assert.True(t, matches("gradle", map[string]string{"MAVEN_REPO_RELEASE_URL": "https://repo.example.com"}))
	assert.False(t, matches("maven", map[string]string{"MAVEN_REPO_URL": "https://repo.example.com"}))
	// no repository: nothing to publish, maven-bundle-sign signs the bundle of a release
	assert.False(t, matches("gradle", map[string]string{}))
}

func TestGradlePublishCentralPortalSkipsSnapshots(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION": "false",
		"MAVEN_VERSION":        "main-SNAPSHOT",
		"MAVEN_REPO_URL":       "https://central.sonatype.com",
	}, false), nil)

	err := Action{Sdk: sdk}.Execute()
	assert.NoError(t, err)
	sdk.AssertNotCalled(t, "ArtifactListV1", mock.Anything)
	sdk.AssertNotCalled(t, "ExecuteCommandV1", mock.Anything)
}

func TestGradlePublishCentralPortalRequiresBundle(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION":   "false",
		"MAVEN_REPO_RELEASE_URL": "https://central.sonatype.com",
	}, false), nil)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{}, nil)

	err := Action{Sdk: sdk}.Execute()
	assert.ErrorContains(t, err, "the maven central portal needs the bundle")
	sdk.AssertNotCalled(t, "ExecuteCommandV1", mock.Anything)
}

func TestGradlePublishCentralPortalInvalidPublishingType(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION":          "false",
		"MAVEN_REPO_RELEASE_URL":        "https://central.sonatype.com",
		"MAVEN_CENTRAL_PUBLISHING_TYPE": "manual",
	}, false), nil)

	err := Action{Sdk: sdk}.Execute()
	assert.ErrorContains(t, err, "invalid MAVEN_CENTRAL_PUBLISHING_TYPE")
}
