package mavenpublish

import (
	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/maven/mavencommon"
	"github.com/cidverse/cid/pkg/core/actionsdk"

	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMavenPublish(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(mavencommon.MavenTestData(map[string]string{
		"WRAPPER_VERIFICATION": "false",
		"MAVEN_REPO_URL":       "http://localhost:9100/test",
		"MAVEN_REPO_USERNAME":  "admin",
		"MAVEN_REPO_PASSWORD":  "secret",
	}, false), nil)
	sdk.On("FileExistsV1", "/my-project/.mvn/wrapper/maven-wrapper.jar").Return(true)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `java -Dmaven.multiModuleProjectDirectory="/my-project" -classpath "/my-project/.mvn/wrapper/maven-wrapper.jar" org.apache.maven.wrapper.MavenWrapperMain versions:set -DnewVersion="1.0.0"`,
		WorkDir: "/my-project",
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)
	sdk.On("FileWriteV1", "/my-project/.tmp/maven-settings.xml", []byte(settingsXML)).Return(nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `java -Dmaven.multiModuleProjectDirectory="/my-project" -classpath "/my-project/.mvn/wrapper/maven-wrapper.jar" org.apache.maven.wrapper.MavenWrapperMain deploy --batch-mode -DskipTests -DaltDeploymentRepository="cid-maven-repo::default::http://localhost:9100/test" --settings "/my-project/.tmp/maven-settings.xml" -Dsigstore.skip=true`,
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

func TestMavenPublishSigstoreGitLab(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(mavencommon.MavenTestData(map[string]string{
		"MAVEN_REPO_URL":        "http://localhost:9100/test",
		"NCI_REPOSITORY_REMOTE": "https://gitlab.com/cidverse/cid.git",
		"SIGSTORE_ID_TOKEN":     "gitlab-id-token",
	}, false), nil)
	sdk.On("FileExistsV1", "/my-project/.mvn/wrapper/maven-wrapper.jar").Return(false)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `mvn versions:set -DnewVersion="1.0.0"`,
		WorkDir: "/my-project",
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `mvn deploy --batch-mode -DskipTests -DaltDeploymentRepository="cid-maven-repo::default::http://localhost:9100/test"`,
		WorkDir: "/my-project",
		Env: map[string]string{
			"MAVEN_REPO_URL":         "http://localhost:9100/test",
			"MAVEN_REPO_USERNAME":    "",
			"MAVEN_REPO_PASSWORD":    "",
			"SIGSTORE_JAVA_ID_TOKEN": "gitlab-id-token",
		},
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestMavenPublishSigstoreOptOut(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(mavencommon.MavenTestData(map[string]string{
		"MAVEN_REPO_URL":        "http://localhost:9100/test",
		"NCI_REPOSITORY_REMOTE": "https://gitlab.com/cidverse/cid.git",
		"SIGSTORE_ID_TOKEN":     "gitlab-id-token",
		"CID_SIGSTORE_SIGN":     "false",
	}, false), nil)
	sdk.On("FileExistsV1", "/my-project/.mvn/wrapper/maven-wrapper.jar").Return(false)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `mvn versions:set -DnewVersion="1.0.0"`,
		WorkDir: "/my-project",
	}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)
	sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
		Command: `mvn deploy --batch-mode -DskipTests -DaltDeploymentRepository="cid-maven-repo::default::http://localhost:9100/test" -Dsigstore.skip=true`,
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
}
