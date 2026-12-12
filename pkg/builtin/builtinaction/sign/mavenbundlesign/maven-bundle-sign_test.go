package mavenbundlesign

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/gradle/gradlecommon"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/core/catalog"
	"github.com/cidverse/cid/pkg/core/rules"
	"github.com/cidverse/cid/pkg/lib/mavenrepo"
	"github.com/cidverse/repoanalyzer/analyzerapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var bundleQuery = actionsdk.ArtifactListRequest{Query: `artifact_type == "maven-bundle" && module == "my-module"`}

func testMavenBundle(t *testing.T, version string) []byte {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, content := range map[string]string{
		"com/example/lib/" + version + "/lib-" + version + ".jar": "jar",
		"com/example/lib/" + version + "/lib-" + version + ".pom": "<project><version>" + version + "</version></project>",
	} {
		fw, err := w.Create(name)
		require.NoError(t, err)
		_, err = fw.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return buf.Bytes()
}

func setup(t *testing.T, env map[string]string, version string) *actionsdk.MockSDKClient {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(env, false), nil)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|maven-bundle|lib.bundle.zip", Module: "my-module", Name: "lib.bundle.zip", Type: common.ArtifactTypeMavenBundle, Format: common.ArtifactFormatZip},
	}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|maven-bundle|lib.bundle.zip"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{Bytes: testMavenBundle(t, version)}, nil)
	return sdk
}

func TestMavenBundleSign(t *testing.T) {
	sdk := setup(t, map[string]string{}, "1.0.0")
	var upload actionsdk.ArtifactUploadRequest
	sdk.On("ArtifactUploadV1", mock.Anything).Run(func(args mock.Arguments) {
		upload = args.Get(0).(actionsdk.ArtifactUploadRequest)
	}).Return("", "hash", nil).Once()

	err := Action{Sdk: sdk}.Execute()
	require.NoError(t, err)

	assert.Equal(t, "/my-project/.tmp/lib.release.bundle.zip", upload.File)
	assert.Equal(t, common.ArtifactTypeMavenReleaseBundle, upload.Type)
	assert.Equal(t, common.ArtifactFormatZip, upload.Format)
	assert.Equal(t, "my-module", upload.Module)
	releaseBundle, err := mavenrepo.ReadBundle(upload.ContentBytes)
	require.NoError(t, err)
	assert.Contains(t, releaseBundle.Paths(), "com/example/lib/1.0.0/lib-1.0.0.jar")
	assert.Contains(t, releaseBundle.Paths(), "com/example/lib/1.0.0/lib-1.0.0.jar.sha1")
}

func TestMavenBundleSignInvalidKey(t *testing.T) {
	sdk := setup(t, map[string]string{"MAVEN_GPG_SIGN_PRIVATEKEY": "not-a-key"}, "1.0.0")

	err := Action{Sdk: sdk}.Execute()
	assert.Error(t, err)
	sdk.AssertNotCalled(t, "ArtifactUploadV1", mock.Anything)
}

func TestMavenBundleSignSkipsSnapshots(t *testing.T) {
	sdk := setup(t, map[string]string{"MAVEN_GPG_SIGN_PRIVATEKEY": "not-a-key"}, "main-abc-SNAPSHOT")

	err := Action{Sdk: sdk}.Execute()
	require.NoError(t, err)
	sdk.AssertNotCalled(t, "ArtifactUploadV1", mock.Anything)
}

func TestMavenBundleSignWithoutBundle(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{}, false), nil)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{}, nil)

	err := Action{Sdk: sdk}.Execute()
	require.NoError(t, err)
	sdk.AssertNotCalled(t, "ArtifactUploadV1", mock.Anything)
}

func TestMavenBundleSignRule(t *testing.T) {
	matches := func(bs analyzerapi.ProjectBuildSystem) bool {
		rule := Action{}.Metadata().Rules[0]
		return rules.EvaluateRule(catalog.WorkflowRule{Type: catalog.WorkflowExpressionCEL, Expression: rule.Expression}, rules.GetModuleRuleContext(map[string]string{}, &analyzerapi.ProjectModule{BuildSystem: bs}))
	}

	assert.True(t, matches("gradle"))
	assert.True(t, matches("maven"))
	assert.False(t, matches("gomod"))
}
