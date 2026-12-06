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
		"com/example/lib/" + version + "/lib-" + version + ".pom": "<project/>",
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
	var mu sync.Mutex
	files := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		assert.Equal(t, "release-token", req.Header.Get("Deploy-Token"))
		p := strings.TrimPrefix(req.URL.Path, "/releases/")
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
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|maven-bundle|lib-1.0.0.bundle.zip"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{Bytes: testMavenBundle(t, "1.0.0")}, nil)
	var upload actionsdk.ArtifactUploadRequest
	sdk.On("ArtifactUploadV1", mock.Anything).Run(func(args mock.Arguments) {
		upload = args.Get(0).(actionsdk.ArtifactUploadRequest)
	}).Return("", "hash", nil).Once()

	action := Action{Sdk: sdk}
	err := action.Execute()
	require.NoError(t, err)
	sdk.AssertNotCalled(t, "ExecuteCommandV1", mock.Anything)

	// uploaded as built, with checksums
	assert.Equal(t, []byte("jar"), files["com/example/lib/1.0.0/lib-1.0.0.jar"])
	assert.Equal(t, mavenrepo.Checksums([]byte("jar"))[".sha1"], string(files["com/example/lib/1.0.0/lib-1.0.0.jar.sha1"]))
	assert.Contains(t, files, "com/example/lib/1.0.0/lib-1.0.0.pom.sha512")

	// signed bundle stored as release asset
	assert.Equal(t, "/my-project/.tmp/lib-1.0.0.release.bundle.zip", upload.File)
	assert.Equal(t, common.ArtifactTypeMavenReleaseBundle, upload.Type)
	assert.Equal(t, common.ArtifactFormatZip, upload.Format)
	assert.Equal(t, "my-module", upload.Module)
	releaseBundle, err := mavenrepo.ReadBundle(upload.ContentBytes)
	require.NoError(t, err)
	assert.Contains(t, releaseBundle.Paths(), "com/example/lib/1.0.0/lib-1.0.0.jar.md5")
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
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|maven-bundle|lib-0.9.0.bundle.zip"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{Bytes: testMavenBundle(t, "0.9.0")}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.ErrorContains(t, err, "expected version 1.0.0")
}
