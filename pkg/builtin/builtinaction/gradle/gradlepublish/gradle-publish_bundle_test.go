package gradlepublish

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/gradle/gradlecommon"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/mavenrepo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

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

// testRepository is an in-memory maven repository, it records the uploaded files.
func testRepository(t *testing.T) (*httptest.Server, map[string][]byte) {
	return testRepositoryAt(t, "releases", "release-token")
}

func testRepositoryAt(t *testing.T, name string, token string) (*httptest.Server, map[string][]byte) {
	var mu sync.Mutex
	files := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		assert.Equal(t, token, req.Header.Get("Deploy-Token"))
		p := strings.TrimPrefix(req.URL.Path, "/"+name+"/")
		switch req.Method {
		case http.MethodPut:
			content, _ := io.ReadAll(req.Body)
			files[p] = content
			w.WriteHeader(http.StatusCreated)
		case http.MethodGet:
			content, ok := files[p]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(content)
		}
	}))
	t.Cleanup(server.Close)
	return server, files
}

// releaseBundleQuery lists the signed bundles (maven-bundle-sign) of the test module
var releaseBundleQuery = actionsdk.ArtifactListRequest{Query: `artifact_type == "maven-release-bundle" && module == "my-module"`}

func TestGradlePublishBundle(t *testing.T) {
	server, files := testRepository(t)

	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION":            "false",
		"MAVEN_REPO_RELEASE_URL":          server.URL + "/releases",
		"MAVEN_REPO_RELEASE_HEADER_NAME":  "Deploy-Token",
		"MAVEN_REPO_RELEASE_HEADER_VALUE": "release-token",
	}, false), nil)
	sdk.On("FileExistsV1", "/my-project/gradlew").Return(true)
	sdk.On("FileExistsV1", "/my-project/gradle/wrapper/gradle-wrapper.jar").Return(true)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|maven-bundle|lib-1.0.0.bundle.zip", Module: "my-module", Name: "lib-1.0.0.bundle.zip", Type: common.ArtifactTypeMavenBundle, Format: common.ArtifactFormatZip},
	}, nil)
	sdk.On("ArtifactListV1", releaseBundleQuery).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|maven-release-bundle|lib-1.0.0.release.bundle.zip", Module: "my-module", Name: "lib-1.0.0.release.bundle.zip", Type: common.ArtifactTypeMavenReleaseBundle, Format: common.ArtifactFormatZip},
	}, nil)
	signed, err := mavenrepo.ReadBundle(testMavenBundle(t, "1.0.0"))
	require.NoError(t, err)
	_, err = signed.Sign(".asc", func([]byte) ([]byte, error) { return []byte("signature"), nil })
	require.NoError(t, err)
	signed.UpdateChecksums()
	signedZip, err := signed.Zip()
	require.NoError(t, err)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|maven-release-bundle|lib-1.0.0.release.bundle.zip"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{Bytes: signedZip}, nil)

	action := Action{Sdk: sdk}
	err = action.Execute()
	require.NoError(t, err)
	sdk.AssertNotCalled(t, "ExecuteCommandV1", mock.Anything)
	sdk.AssertNotCalled(t, "ArtifactUploadV1", mock.Anything)

	// the signed bundle is uploaded as it is
	assert.Equal(t, []byte("jar"), files["com/example/lib/1.0.0/lib-1.0.0.jar"])
	assert.Equal(t, []byte("signature"), files["com/example/lib/1.0.0/lib-1.0.0.jar.asc"])
	assert.Equal(t, mavenrepo.Checksums([]byte("jar"))[".sha1"], string(files["com/example/lib/1.0.0/lib-1.0.0.jar.sha1"]))
	assert.Contains(t, files, "com/example/lib/1.0.0/lib-1.0.0.pom.sha512")
}

func TestGradlePublishBundleUnsigned(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION": "false",
		"MAVEN_REPO_URL":       "http://localhost:9100/test",
	}, false), nil)
	sdk.On("FileExistsV1", "/my-project/gradlew").Return(true)
	sdk.On("FileExistsV1", "/my-project/gradle/wrapper/gradle-wrapper.jar").Return(true)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|maven-bundle|lib-1.0.0.bundle.zip", Module: "my-module", Name: "lib-1.0.0.bundle.zip", Type: common.ArtifactTypeMavenBundle, Format: common.ArtifactFormatZip},
	}, nil)
	sdk.On("ArtifactListV1", releaseBundleQuery).Return([]*actionsdk.Artifact{}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.ErrorContains(t, err, "no signed maven bundle found")
	sdk.AssertNotCalled(t, "ExecuteCommandV1", mock.Anything)
}

func TestGradlePublishBundleVersionMismatch(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION": "false",
		"MAVEN_REPO_URL":       "http://localhost:9100/test",
	}, false), nil)
	sdk.On("FileExistsV1", "/my-project/gradlew").Return(true)
	sdk.On("FileExistsV1", "/my-project/gradle/wrapper/gradle-wrapper.jar").Return(true)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|maven-bundle|lib-0.9.0.bundle.zip", Module: "my-module", Name: "lib-0.9.0.bundle.zip", Type: common.ArtifactTypeMavenBundle, Format: common.ArtifactFormatZip},
	}, nil)
	sdk.On("ArtifactListV1", releaseBundleQuery).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|maven-release-bundle|lib-0.9.0.release.bundle.zip", Module: "my-module", Name: "lib-0.9.0.release.bundle.zip", Type: common.ArtifactTypeMavenReleaseBundle, Format: common.ArtifactFormatZip},
	}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|maven-release-bundle|lib-0.9.0.release.bundle.zip"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{Bytes: testMavenBundle(t, "0.9.0")}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.ErrorContains(t, err, "expected version 1.0.0")
}

// TestGradlePublishBundleSnapshot: unsigned, unique version, no release bundle, no alias for a configured MAVEN_VERSION.
func TestGradlePublishBundleSnapshot(t *testing.T) {
	server, files := testRepositoryAt(t, "snapshots", "snapshot-token")

	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION":             "false",
		"MAVEN_VERSION":                    "main-abc-SNAPSHOT",
		"MAVEN_REPO_SNAPSHOT_URL":          server.URL + "/snapshots",
		"MAVEN_REPO_SNAPSHOT_HEADER_NAME":  "Deploy-Token",
		"MAVEN_REPO_SNAPSHOT_HEADER_VALUE": "snapshot-token",
		"MAVEN_GPG_SIGN_PRIVATEKEY":        "not-a-key",
		"MAVEN_GPG_SIGN_PASSWORD":          "password",
	}, false), nil)
	sdk.On("FileExistsV1", "/my-project/gradlew").Return(true)
	sdk.On("FileExistsV1", "/my-project/gradle/wrapper/gradle-wrapper.jar").Return(true)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|maven-bundle|lib.bundle.zip", Module: "my-module", Name: "lib.bundle.zip", Type: common.ArtifactTypeMavenBundle, Format: common.ArtifactFormatZip},
	}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|maven-bundle|lib.bundle.zip"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{Bytes: testMavenBundle(t, "main-abc-SNAPSHOT")}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	require.NoError(t, err)
	sdk.AssertNotCalled(t, "ExecuteCommandV1", mock.Anything)
	sdk.AssertNotCalled(t, "ArtifactUploadV1", mock.Anything)

	var jar string
	for p := range files {
		assert.False(t, strings.HasSuffix(p, ".asc"), p)
		if strings.HasSuffix(p, ".jar") {
			jar = p
		}
	}
	assert.Regexp(t, `^com/example/lib/main-abc-SNAPSHOT/lib-main-abc-\d{8}\.\d{6}-1\.jar$`, jar)
	assert.Contains(t, string(files["com/example/lib/main-abc-SNAPSHOT/maven-metadata.xml"]), "<buildNumber>1</buildNumber>")
	assert.Contains(t, string(files["com/example/lib/maven-metadata.xml"]), "<version>main-abc-SNAPSHOT</version>")
	for p := range files {
		assert.True(t, strings.HasPrefix(p, "com/example/lib/main-abc-SNAPSHOT/") || p == "com/example/lib/maven-metadata.xml" || strings.HasPrefix(p, "com/example/lib/maven-metadata.xml."), p)
	}
}

// TestGradlePublishBundleSnapshotAlias: branch snapshots are also published as main-SNAPSHOT.
func TestGradlePublishBundleSnapshotAlias(t *testing.T) {
	server, files := testRepositoryAt(t, "snapshots", "snapshot-token")

	sdk := common.TestSetup(t)
	data := gradlecommon.GradleTestData(map[string]string{
		"WRAPPER_VERIFICATION":             "false",
		"MAVEN_REPO_SNAPSHOT_URL":          server.URL + "/snapshots",
		"MAVEN_REPO_SNAPSHOT_HEADER_NAME":  "Deploy-Token",
		"MAVEN_REPO_SNAPSHOT_HEADER_VALUE": "snapshot-token",
	}, false)
	data.Env["NCI_COMMIT_REF_TYPE"] = "branch"
	data.Env["NCI_COMMIT_REF_RELEASE"] = "main"
	data.Env["NCI_COMMIT_HASH_SHORT"] = "abc1234"
	sdk.On("ModuleExecutionContextV1").Return(data, nil)
	sdk.On("FileExistsV1", "/my-project/gradlew").Return(true)
	sdk.On("FileExistsV1", "/my-project/gradle/wrapper/gradle-wrapper.jar").Return(true)
	sdk.On("ArtifactListV1", bundleQuery).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|maven-bundle|lib.bundle.zip", Module: "my-module", Name: "lib.bundle.zip", Type: common.ArtifactTypeMavenBundle, Format: common.ArtifactFormatZip},
	}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|maven-bundle|lib.bundle.zip"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{Bytes: testMavenBundle(t, "main-abc1234-SNAPSHOT")}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	require.NoError(t, err)

	var commitPom, aliasPom string
	for p, content := range files {
		switch {
		case strings.HasPrefix(p, "com/example/lib/main-abc1234-SNAPSHOT/lib-main-abc1234-") && strings.HasSuffix(p, ".pom"):
			commitPom = string(content)
		case strings.HasPrefix(p, "com/example/lib/main-SNAPSHOT/lib-main-") && strings.HasSuffix(p, ".pom"):
			aliasPom = string(content)
		}
	}
	assert.Equal(t, "<project><version>main-abc1234-SNAPSHOT</version></project>", commitPom)
	assert.Equal(t, "<project><version>main-SNAPSHOT</version></project>", aliasPom)
	assert.Contains(t, string(files["com/example/lib/main-SNAPSHOT/maven-metadata.xml"]), "<version>main-SNAPSHOT</version>")

	// both versions listed, the commit version is the latest
	metadata := string(files["com/example/lib/maven-metadata.xml"])
	assert.Contains(t, metadata, "<version>main-SNAPSHOT</version>")
	assert.Contains(t, metadata, "<version>main-abc1234-SNAPSHOT</version>")
	assert.Contains(t, metadata, "<latest>main-abc1234-SNAPSHOT</latest>")
}
