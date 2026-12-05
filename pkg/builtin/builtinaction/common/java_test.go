package common

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// testZip builds a zip archive from name -> content pairs, a name ending in "/" is a directory.
func testZip(t *testing.T, files ...[2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range files {
		fw, err := w.Create(f[0])
		require.NoError(t, err)
		_, err = fw.Write([]byte(f[1]))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return buf.Bytes()
}

func testJar(t *testing.T, manifest string) []byte {
	return testZip(t, [2]string{"META-INF/MANIFEST.MF", manifest}, [2]string{"com/example/App.class", "class"})
}

func sha256Hex(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func TestIsExecutableJar(t *testing.T) {
	assert.True(t, IsExecutableJar(testJar(t, "Manifest-Version: 1.0\r\nMain-Class: com.example.App\r\n\r\n")))
	assert.True(t, IsExecutableJar(testJar(t, "Manifest-Version: 1.0\nMain-Class: org.springframework.boot.loader.launch.Jar\n Launcher\nStart-Class: com.example.App\n")))
	assert.False(t, IsExecutableJar(testJar(t, "Manifest-Version: 1.0\nCreated-By: Gradle\n")), "library jar")
	assert.False(t, IsExecutableJar(testJar(t, "Manifest-Version: 1.0\n\nName: com/example/\nMain-Class: com.example.App\n")), "only the main section counts")
	assert.False(t, IsExecutableJar(testZip(t, [2]string{"com/example/App.class", "class"})), "no manifest")
	assert.False(t, IsExecutableJar([]byte("not a zip")))
}

func TestManifestAttributeContinuation(t *testing.T) {
	manifest := "Manifest-Version: 1.0\r\nMain-Class: com.example.very.long.package.na\r\n me.App\r\nCreated-By: Gradle\r\n"
	assert.Equal(t, "com.example.very.long.package.name.App", manifestAttribute(strings.NewReader(manifest), "Main-Class"))
	assert.Equal(t, "Gradle", manifestAttribute(strings.NewReader(manifest), "created-by"))
	assert.Equal(t, "", manifestAttribute(strings.NewReader(manifest), "Start-Class"))
}

func TestIsReleaseJarName(t *testing.T) {
	assert.True(t, isReleaseJarName("app-1.0.0.jar"))
	assert.True(t, isReleaseJarName("app-1.0.0-all.jar"))
	assert.False(t, isReleaseJarName("app-1.0.0-plain.jar"))
	assert.False(t, isReleaseJarName("app-1.0.0-sources.jar"))
	assert.False(t, isReleaseJarName("app-1.0.0-javadoc.jar"))
	assert.False(t, isReleaseJarName("original-app-1.0.0.jar"))
}

func TestIsMavenBundle(t *testing.T) {
	assert.True(t, IsMavenBundle(testZip(t, [2]string{"com/example/lib/1.0.0/lib-1.0.0.pom", "<project/>"})))
	assert.True(t, IsMavenBundle(testZip(t, [2]string{"com/example/lib/1.0.0-SNAPSHOT/lib-1.0.0-SNAPSHOT.pom", "<project/>"})), "snapshot, non-unique")
	assert.True(t, IsMavenBundle(testZip(t, [2]string{"com/example/lib/main-51d672c-SNAPSHOT/lib-main-51d672c-20261205.101500-1.pom", "<project/>"})), "snapshot, timestamped")
	assert.False(t, IsMavenBundle(testZip(t, [2]string{"com/example/lib/1.0.0-SNAPSHOT/other-1.0.0-20261205.101500-1.pom", "<project/>"})), "snapshot, other artifact")
	assert.False(t, IsMavenBundle(testZip(t, [2]string{"lib-1.0.0.pom", "<project/>"})), "not in repository layout")
	assert.False(t, IsMavenBundle(testZip(t, [2]string{"com/example/lib/1.0.0/other.pom", "<project/>"})), "pom name does not match artifact / version")
	assert.False(t, IsMavenBundle(testZip(t, [2]string{"com/example/lib/1.0.0/lib-1.0.0.jar", "jar"})), "no pom")
	assert.False(t, IsMavenBundle([]byte("not a zip")))
}

func TestMavenBundleEntries(t *testing.T) {
	bundle := testZip(t,
		[2]string{"com/example/lib/1.0.0/", ""},
		[2]string{"com/example/lib/1.0.0/lib-1.0.0.pom", "pom"},
		[2]string{"com/example/lib/1.0.0/lib-1.0.0.pom.asc", "sig"},
		[2]string{"com/example/lib/1.0.0/lib-1.0.0.jar", "jar"},
		[2]string{"com/example/lib/1.0.0/lib-1.0.0.jar.md5", "md5"},
		[2]string{"com/example/lib/1.0.0/lib-1.0.0.jar.sha1", "sha1"},
		[2]string{"com/example/lib/1.0.0/lib-1.0.0.jar.sigstore.json", "{}"},
		[2]string{"com/example/lib/1.0.0/lib-1.0.0.module", "module"},
	)

	entries, err := MavenBundleEntries(bundle)
	require.NoError(t, err)
	assert.Equal(t, []MavenBundleEntry{
		{Path: "com/example/lib/1.0.0/lib-1.0.0.jar", SHA256: sha256Hex("jar")},
		{Path: "com/example/lib/1.0.0/lib-1.0.0.module", SHA256: sha256Hex("module")},
		{Path: "com/example/lib/1.0.0/lib-1.0.0.pom", SHA256: sha256Hex("pom")},
	}, entries)

	_, err = MavenBundleEntries([]byte("not a zip"))
	assert.Error(t, err)
}

func TestDiscoverJavaArtifacts(t *testing.T) {
	sdk := TestSetup(t)
	module := &actionsdk.ProjectModule{
		ModuleDir:  "/my-project",
		Slug:       "my-module",
		Submodules: []*actionsdk.ProjectModule{{ModuleDir: "/my-project/app"}},
	}
	discovery := JavaArtifactDiscovery{JarDirs: []string{"build/libs"}, BundleDirs: []string{"build/distributions"}, BundleSuffixes: []string{".bundle.zip"}}

	app := string(testJar(t, "Main-Class: com.example.App\n"))
	lib := string(testJar(t, "Created-By: Gradle\n"))
	bundle := string(testZip(t, [2]string{"com/example/lib/1.0.0/lib-1.0.0.pom", "pom"}))

	// root project: library with a bundle
	sdk.On("FileExistsV1", "/my-project/build/libs").Return(true)
	sdk.On("FileListV1", actionsdk.FileV1Request{Directory: "/my-project/build/libs", Extensions: []string{".jar"}}).Return([]actionsdk.File{
		actionsdk.NewFile("/my-project/build/libs/lib-1.0.0.jar"),
		actionsdk.NewFile("/my-project/build/libs/nested/app-1.0.0.jar"), // not directly in the directory
	}, nil)
	sdk.On("FileReadV1", "/my-project/build/libs/lib-1.0.0.jar").Return(lib, nil)
	sdk.On("FileExistsV1", "/my-project/build/distributions").Return(true)
	sdk.On("FileListV1", actionsdk.FileV1Request{Directory: "/my-project/build/distributions", Extensions: []string{".bundle.zip"}}).Return([]actionsdk.File{
		actionsdk.NewFile("/my-project/build/distributions/lib-1.0.0.bundle.zip"),
		actionsdk.NewFile("/my-project/build/distributions/other.bundle.zip"),
	}, nil)
	sdk.On("FileReadV1", "/my-project/build/distributions/lib-1.0.0.bundle.zip").Return(bundle, nil)
	sdk.On("FileReadV1", "/my-project/build/distributions/other.bundle.zip").Return("not a zip", nil) // content check

	// app subproject: executable jar, no bundle
	sdk.On("FileExistsV1", "/my-project/app/build/libs").Return(true)
	sdk.On("FileListV1", actionsdk.FileV1Request{Directory: "/my-project/app/build/libs", Extensions: []string{".jar"}}).Return([]actionsdk.File{
		actionsdk.NewFile("/my-project/app/build/libs/app-1.0.0.jar"),
		actionsdk.NewFile("/my-project/app/build/libs/app-1.0.0-plain.jar"),
	}, nil)
	sdk.On("FileReadV1", "/my-project/app/build/libs/app-1.0.0.jar").Return(app, nil)
	sdk.On("FileExistsV1", "/my-project/app/build/distributions").Return(false)

	sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{File: "/my-project/app/build/libs/app-1.0.0.jar", Module: "my-module", Type: "binary", Format: BinaryFormatJar}).Return("", "", nil).Once()
	sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{File: "/my-project/build/distributions/lib-1.0.0.bundle.zip", Module: "my-module", Type: ArtifactTypeMavenBundle, Format: ArtifactFormatZip}).Return("", "", nil).Once()

	require.NoError(t, DiscoverJavaArtifacts(sdk, module, discovery))
	sdk.AssertNumberOfCalls(t, "ArtifactUploadV1", 2)
}

func TestDiscoverJavaArtifactsSkipsDuplicateNames(t *testing.T) {
	sdk := TestSetup(t)
	module := &actionsdk.ProjectModule{
		ModuleDir:  "/my-project",
		Slug:       "my-module",
		Submodules: []*actionsdk.ProjectModule{{ModuleDir: "/my-project/sub"}},
	}
	discovery := JavaArtifactDiscovery{JarDirs: []string{"target"}}
	app := string(testJar(t, "Main-Class: com.example.App\n"))

	for _, dir := range []string{"/my-project/target", "/my-project/sub/target"} {
		sdk.On("FileExistsV1", dir).Return(true)
		sdk.On("FileListV1", actionsdk.FileV1Request{Directory: dir, Extensions: []string{".jar"}}).Return([]actionsdk.File{actionsdk.NewFile(dir + "/app.jar")}, nil)
		sdk.On("FileReadV1", dir+"/app.jar").Return(app, nil)
	}
	sdk.On("ArtifactUploadV1", mock.MatchedBy(func(r actionsdk.ArtifactUploadRequest) bool {
		return r.File == "/my-project/target/app.jar"
	})).Return("", "", nil).Once()

	require.NoError(t, DiscoverJavaArtifacts(sdk, module, discovery))
	sdk.AssertNumberOfCalls(t, "ArtifactUploadV1", 1)
}
