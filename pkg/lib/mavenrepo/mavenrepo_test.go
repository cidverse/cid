package mavenrepo

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testMetadata = `<?xml version="1.0" encoding="UTF-8"?>
<metadata>
  <groupId>com.example</groupId>
  <artifactId>lib</artifactId>
  <versioning>
    <latest>1.1.0</latest>
    <release>1.1.0</release>
    <versions>
      <version>1.1.0</version>
    </versions>
    <lastUpdated>20260101000000</lastUpdated>
  </versioning>
</metadata>
`

const testRemoteMetadata = `<?xml version="1.0" encoding="UTF-8"?>
<metadata modelVersion="1.1.0">
  <groupId>com.example</groupId>
  <artifactId>lib</artifactId>
  <versioning>
    <latest>1.0.0</latest>
    <release>1.0.0</release>
    <versions>
      <version>0.9.0</version>
      <version>1.0.0</version>
    </versions>
    <lastUpdated>20250101000000</lastUpdated>
  </versioning>
</metadata>
`

// testBundle is a bundle as written by gradle publishing to a local file repository: files, checksums and metadata.
func testBundle(t *testing.T) []byte {
	files := map[string]string{
		"com/example/lib/1.1.0/lib-1.1.0.jar":         "jar",
		"com/example/lib/1.1.0/lib-1.1.0.jar.md5":     "stale",
		"com/example/lib/1.1.0/lib-1.1.0.jar.sha1":    "stale",
		"com/example/lib/1.1.0/lib-1.1.0.pom":         "<project/>",
		"com/example/lib/1.1.0/lib-1.1.0.module":      "{}",
		"com/example/lib/1.1.0/lib-1.1.0-sources.jar": "sources",
		"com/example/lib/maven-metadata.xml":          testMetadata,
		"com/example/lib/maven-metadata.xml.sha1":     "stale",
		"com/example/lib/maven-metadata-local.xml":    "local",
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	_, err := w.Create("com/example/")
	require.NoError(t, err)
	for name, content := range files {
		fw, createErr := w.Create(name)
		require.NoError(t, createErr)
		_, err = fw.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return buf.Bytes()
}

func TestReadBundle(t *testing.T) {
	b, err := ReadBundle(testBundle(t))
	require.NoError(t, err)

	assert.NotContains(t, b.Paths(), "com/example/lib/maven-metadata-local.xml")
	assert.NotContains(t, b.Paths(), "com/example/")
	assert.Equal(t, []Coordinate{{GroupID: "com.example", ArtifactID: "lib", Version: "1.1.0"}}, b.Publications())
}

func TestPublicationsSnapshot(t *testing.T) {
	c, ok := pomCoordinate("com/example/lib/1.1.0-SNAPSHOT/lib-1.1.0-20260101.120000-3.pom")
	assert.True(t, ok)
	assert.Equal(t, "com.example:lib:1.1.0-SNAPSHOT", c.String())

	_, ok = pomCoordinate("com/example/lib/1.1.0/other-1.1.0.pom")
	assert.False(t, ok)
}

func TestBundleSignAndChecksums(t *testing.T) {
	b, err := ReadBundle(testBundle(t))
	require.NoError(t, err)
	b.Set("com/example/lib/1.1.0/lib-1.1.0.pom.asc", []byte("existing"))

	count, err := b.Sign(".asc", func(content []byte) ([]byte, error) { return append([]byte("sig:"), content...), nil })
	require.NoError(t, err)
	assert.Equal(t, 3, count) // jar, sources jar, module - the pom keeps its signature, metadata is not signed

	sig, ok := b.File("com/example/lib/1.1.0/lib-1.1.0.jar.asc")
	assert.True(t, ok)
	assert.Equal(t, "sig:jar", string(sig))
	sig, _ = b.File("com/example/lib/1.1.0/lib-1.1.0.pom.asc")
	assert.Equal(t, "existing", string(sig))
	_, ok = b.File("com/example/lib/maven-metadata.xml.asc")
	assert.False(t, ok)

	b.UpdateChecksums()
	sha1, _ := b.File("com/example/lib/1.1.0/lib-1.1.0.jar.sha1")
	assert.Equal(t, Checksums([]byte("jar"))[".sha1"], string(sha1))
	for _, p := range []string{"com/example/lib/1.1.0/lib-1.1.0.jar.asc.sha512", "com/example/lib/maven-metadata.xml.md5", "com/example/lib/1.1.0/lib-1.1.0.module.sha256"} {
		_, ok = b.File(p)
		assert.True(t, ok, p)
	}
	_, ok = b.File("com/example/lib/1.1.0/lib-1.1.0.jar.sha1.md5")
	assert.False(t, ok)

	// equal content, equal zip
	z1, err := b.Zip()
	require.NoError(t, err)
	z2, err := b.Zip()
	require.NoError(t, err)
	assert.Equal(t, z1, z2)
	reread, err := ReadBundle(z1)
	require.NoError(t, err)
	assert.Equal(t, b.Paths(), reread.Paths())
}

func TestMergeMetadata(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 11, 12, 0, time.UTC)

	merged, err := MergeMetadata([]byte(testRemoteMetadata), []byte(testMetadata), now)
	require.NoError(t, err)
	out := string(merged)
	assert.Contains(t, out, `modelVersion="1.1.0"`)
	assert.Contains(t, out, "<latest>1.1.0</latest>")
	assert.Contains(t, out, "<release>1.1.0</release>")
	assert.Contains(t, out, "<version>0.9.0</version>\n      <version>1.0.0</version>\n      <version>1.1.0</version>")
	assert.Contains(t, out, "<lastUpdated>20261206101112</lastUpdated>")

	// new artifact
	merged, err = MergeMetadata(nil, []byte(testMetadata), now)
	require.NoError(t, err)
	assert.Contains(t, string(merged), "<versions>\n      <version>1.1.0</version>\n    </versions>")

	// different artifact
	_, err = MergeMetadata([]byte(strings.Replace(testRemoteMetadata, "<artifactId>lib</artifactId>", "<artifactId>other</artifactId>", 1)), []byte(testMetadata), now)
	assert.Error(t, err)
}

// testRepository is an in-memory maven repository accepting PUTs.
type testRepository struct {
	mu    sync.Mutex
	files map[string][]byte
	puts  []string
	auth  []string
}

func (r *testRepository) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := strings.TrimPrefix(req.URL.Path, "/repo/")
	r.auth = append(r.auth, req.Header.Get("Deploy-Token"))
	switch req.Method {
	case http.MethodGet:
		content, ok := r.files[p]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(content)
	case http.MethodPut:
		content, _ := io.ReadAll(req.Body)
		r.files[p] = content
		r.puts = append(r.puts, p)
		w.WriteHeader(http.StatusCreated)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func TestDeploy(t *testing.T) {
	repo := &testRepository{files: map[string][]byte{
		"com/example/lib/maven-metadata.xml": []byte(testRemoteMetadata),
	}}
	server := httptest.NewServer(repo)
	defer server.Close()

	b, err := ReadBundle(testBundle(t))
	require.NoError(t, err)
	_, err = b.Sign(".asc", func(content []byte) ([]byte, error) { return []byte("sig"), nil })
	require.NoError(t, err)
	b.UpdateChecksums()

	r := Repository{URL: server.URL + "/repo/", HeaderName: "Deploy-Token", HeaderValue: "token"}
	result, err := r.Deploy(context.Background(), b, time.Now(), nil)
	require.NoError(t, err)
	assert.Empty(t, result.Skipped)

	// every file uploaded, the pom after the other publication files, the metadata last
	assert.Equal(t, "com/example/lib/maven-metadata.xml.sha512", repo.puts[len(repo.puts)-1])
	assert.Equal(t, "com/example/lib/maven-metadata.xml", repo.puts[len(repo.puts)-5])
	pomIndex, jarIndex := -1, -1
	for i, p := range repo.puts {
		switch p {
		case "com/example/lib/1.1.0/lib-1.1.0.pom":
			pomIndex = i
		case "com/example/lib/1.1.0/lib-1.1.0.jar":
			jarIndex = i
		}
	}
	assert.Greater(t, pomIndex, jarIndex)
	assert.Equal(t, []byte("jar"), repo.files["com/example/lib/1.1.0/lib-1.1.0.jar"])
	assert.Equal(t, []byte("sig"), repo.files["com/example/lib/1.1.0/lib-1.1.0.jar.asc"])
	assert.Contains(t, string(repo.files["com/example/lib/maven-metadata.xml"]), "<version>1.0.0</version>")
	assert.Contains(t, string(repo.files["com/example/lib/maven-metadata.xml"]), "<version>1.1.0</version>")
	assert.Equal(t, Checksums(repo.files["com/example/lib/maven-metadata.xml"])[".sha1"], string(repo.files["com/example/lib/maven-metadata.xml.sha1"]))
	for _, token := range repo.auth {
		assert.Equal(t, "token", token)
	}

	// rerun with new signatures: existing files and signatures are skipped, only the metadata is uploaded again
	rerun, err := ReadBundle(testBundle(t))
	require.NoError(t, err)
	_, err = rerun.Sign(".asc", func(content []byte) ([]byte, error) { return []byte("other-sig"), nil })
	require.NoError(t, err)
	rerun.UpdateChecksums()
	repo.puts = nil
	_, err = r.Deploy(context.Background(), rerun, time.Now(), nil)
	require.NoError(t, err)
	assert.Equal(t, []byte("sig"), repo.files["com/example/lib/1.1.0/lib-1.1.0.jar.asc"])
	for _, p := range repo.puts {
		assert.True(t, strings.HasPrefix(p, "com/example/lib/maven-metadata.xml"), p)
	}

	// a released file with different content fails
	repo.files["com/example/lib/1.1.0/lib-1.1.0.jar"] = []byte("different")
	_, err = r.Deploy(context.Background(), rerun, time.Now(), nil)
	assert.ErrorContains(t, err, "already exists in the repository with different content")
}

func TestDeployUploadError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPut {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("no permission"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	b, err := ReadBundle(testBundle(t))
	require.NoError(t, err)
	_, err = Repository{URL: server.URL, Username: "user", Password: "pass"}.Deploy(context.Background(), b, time.Now(), nil)
	assert.ErrorContains(t, err, "status 403: no permission")
}

func TestRepositoryURLScheme(t *testing.T) {
	_, err := Repository{URL: "file:///tmp/repo"}.fileURL("a/b.jar")
	assert.Error(t, err)

	u, err := Repository{URL: "https://repo.example.com/maven/"}.fileURL("com/example/lib/1.0.0/lib-1.0.0.jar")
	require.NoError(t, err)
	assert.Equal(t, "https://repo.example.com/maven/com/example/lib/1.0.0/lib-1.0.0.jar", u)
}

// TestDeployMetadataUnreadable: metadata that exists but can't be read is never replaced, its versions would be lost.
func TestDeployMetadataUnreadable(t *testing.T) {
	var metadataPut bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		isMetadata := strings.HasSuffix(req.URL.Path, "/"+MetadataFileName)
		switch {
		case req.Method == http.MethodPut:
			metadataPut = metadataPut || isMetadata
			w.WriteHeader(http.StatusCreated)
		case isMetadata:
			w.WriteHeader(http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	b, err := ReadBundle(testBundle(t))
	require.NoError(t, err)
	_, err = Repository{URL: server.URL}.Deploy(context.Background(), b, time.Now(), nil)
	assert.ErrorContains(t, err, "maven-metadata.xml: status 403")
	assert.False(t, metadataPut)
}

// TestDeployOptionalChecksumRejected: like gradle, a repository rejecting sha256 / sha512 checksums only warns.
func TestDeployOptionalChecksumRejected(t *testing.T) {
	repo := &testRepository{files: map[string][]byte{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPut && (strings.HasSuffix(req.URL.Path, ".sha256") || strings.HasSuffix(req.URL.Path, ".sha512")) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		repo.ServeHTTP(w, req)
	}))
	defer server.Close()

	b, err := ReadBundle(testBundle(t))
	require.NoError(t, err)
	b.UpdateChecksums()
	var warnings []string
	_, err = Repository{URL: server.URL + "/repo"}.Deploy(context.Background(), b, time.Now(), func(level string, message string, fields map[string]interface{}) {
		if level == "warn" {
			warnings = append(warnings, fields["path"].(string))
		}
	})
	require.NoError(t, err)
	assert.Contains(t, warnings, "com/example/lib/1.1.0/lib-1.1.0.jar.sha256")
	assert.Contains(t, warnings, "com/example/lib/maven-metadata.xml.sha512")
	assert.Contains(t, repo.files, "com/example/lib/1.1.0/lib-1.1.0.jar.sha1")
	assert.Contains(t, repo.files, "com/example/lib/maven-metadata.xml.md5")
}

// TestRedirectDropsCredentials: a redirect to another host (e.g. object storage) never gets the repository credentials.
func TestRedirectDropsCredentials(t *testing.T) {
	var storageHeaders http.Header
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		storageHeaders = req.Header.Clone()
		_, _ = w.Write([]byte("jar"))
	}))
	defer storage.Close()
	var repoHeaders []string
	repo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		repoHeaders = append(repoHeaders, req.Header.Get("Deploy-Token"))
		if req.URL.Path == "/same-host" {
			http.Redirect(w, req, "/other-path", http.StatusFound)
			return
		}
		http.Redirect(w, req, storage.URL+"/signed?sig=abc", http.StatusFound)
	}))
	defer repo.Close()

	// custom header
	content, status, err := Repository{URL: repo.URL, HeaderName: "Deploy-Token", HeaderValue: "secret"}.get(context.Background(), "lib.jar")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, []byte("jar"), content)
	assert.Empty(t, storageHeaders.Get("Deploy-Token"))

	// basic auth
	_, _, err = Repository{URL: repo.URL, Username: "user", Password: "pass"}.get(context.Background(), "lib.jar")
	require.NoError(t, err)
	assert.Empty(t, storageHeaders.Get("Authorization"))

	// same host keeps the credentials
	repoHeaders = nil
	_, _, _ = Repository{URL: repo.URL, HeaderName: "Deploy-Token", HeaderValue: "secret"}.get(context.Background(), "same-host")
	assert.Equal(t, []string{"secret", "secret"}, repoHeaders)
}

// TestResolveSnapshots: unique versions continue the repository's build number.
func TestResolveSnapshots(t *testing.T) {
	repo := &testRepository{files: map[string][]byte{
		"com/example/lib/1.1.0-SNAPSHOT/maven-metadata.xml": []byte(`<metadata><versioning><snapshot><timestamp>20260101.120000</timestamp><buildNumber>4</buildNumber></snapshot></versioning></metadata>`),
	}}
	server := httptest.NewServer(repo)
	defer server.Close()

	b := &Bundle{files: map[string][]byte{
		// unique and plain names
		"com/example/lib/1.1.0-SNAPSHOT/lib-1.1.0-20260101.000000-1.pom":      []byte("<project/>"),
		"com/example/lib/1.1.0-SNAPSHOT/lib-1.1.0-20260101.000000-1.module":   []byte(`{"files":[{"name":"lib-1.1.0-SNAPSHOT.jar","url":"lib-1.1.0-SNAPSHOT.jar"}]}`),
		"com/example/lib/1.1.0-SNAPSHOT/lib-1.1.0-20260101.000000-1.pom.sha1": []byte("stale"),
		"com/example/lib/1.1.0-SNAPSHOT/lib-1.1.0-SNAPSHOT-sources.jar":       []byte("sources"),
		"com/example/lib/1.1.0-SNAPSHOT/lib-1.1.0-SNAPSHOT.jar":               []byte("jar"),
		"com/example/lib/1.1.0-SNAPSHOT/lib-1.1.0-SNAPSHOT.jar.asc":           []byte("sig"),
		"com/example/lib/1.1.0-SNAPSHOT/maven-metadata.xml":                   []byte("<metadata/>"),
		"com/example/lib/1.1.0-SNAPSHOT/maven-metadata.xml.md5":               []byte("stale"),
	}}
	now := time.Date(2026, 12, 12, 10, 11, 12, 0, time.UTC)
	r := Repository{URL: server.URL + "/repo"}
	require.NoError(t, r.ResolveSnapshots(context.Background(), b, now))

	dir := "com/example/lib/1.1.0-SNAPSHOT/"
	assert.Equal(t, []string{
		"com/example/lib/1.1.0-SNAPSHOT/lib-1.1.0-20261212.101112-5-sources.jar",
		"com/example/lib/1.1.0-SNAPSHOT/lib-1.1.0-20261212.101112-5.jar",
		"com/example/lib/1.1.0-SNAPSHOT/lib-1.1.0-20261212.101112-5.module",
		"com/example/lib/1.1.0-SNAPSHOT/lib-1.1.0-20261212.101112-5.pom",
		"com/example/lib/1.1.0-SNAPSHOT/maven-metadata.xml",
		"com/example/lib/maven-metadata.xml",
	}, b.Paths())
	assert.Equal(t, []Coordinate{{GroupID: "com.example", ArtifactID: "lib", Version: "1.1.0-SNAPSHOT"}}, b.Publications())

	metadata, _ := b.File(dir + MetadataFileName)
	out := string(metadata)
	assert.Contains(t, out, "<version>1.1.0-SNAPSHOT</version>")
	assert.Contains(t, out, "<timestamp>20261212.101112</timestamp>")
	assert.Contains(t, out, "<buildNumber>5</buildNumber>")
	assert.Contains(t, out, "<classifier>sources</classifier>\n        <extension>jar</extension>\n        <value>1.1.0-20261212.101112-5</value>")
	assert.Contains(t, out, "<extension>module</extension>")
	assert.Contains(t, out, "<extension>pom</extension>")
	assert.NotContains(t, out, "jar.asc") // snapshots are not signed

	// module files reference the renamed files
	module, _ := b.File(dir + "lib-1.1.0-20261212.101112-5.module")
	assert.Equal(t, `{"files":[{"name":"lib-1.1.0-20261212.101112-5.jar","url":"lib-1.1.0-20261212.101112-5.jar"}]}`, string(module))

	// version level metadata is uploaded as is and first
	b.UpdateChecksums()
	_, err := r.Deploy(context.Background(), b, now, nil)
	require.NoError(t, err)
	assert.Contains(t, string(repo.files[dir+MetadataFileName]), "<buildNumber>5</buildNumber>")
	versionIndex, artifactIndex := -1, -1
	for i, p := range repo.puts {
		switch p {
		case dir + MetadataFileName:
			versionIndex = i
		case "com/example/lib/" + MetadataFileName:
			artifactIndex = i
		}
	}
	assert.Less(t, versionIndex, artifactIndex)
}

// TestRetarget: paths and versions in poms, modules and metadata move to the new version.
func TestRetarget(t *testing.T) {
	from, to := "main-abc1234-SNAPSHOT", "main-SNAPSHOT"
	b := &Bundle{files: map[string][]byte{
		"com/example/lib/" + from + "/lib-main-abc1234-20260101.000000-1.jar":     []byte("jar"),
		"com/example/lib/" + from + "/lib-main-abc1234-20260101.000000-1.pom":     []byte("<project><version>" + from + "</version></project>"),
		"com/example/lib/" + from + "/lib-main-abc1234-20260101.000000-1.pom.asc": []byte("sig"),
		"com/example/lib/" + from + "/lib-" + from + "-sources.jar":               []byte("sources"),
		"com/example/lib/" + from + "/lib-main-abc1234-20260101.000000-1.module":  []byte(`{"component":{"version":"` + from + `"},"files":[{"url":"lib-main-abc1234-20260101.000000-1.jar"}]}`),
		"com/example/lib/" + from + "/maven-metadata.xml":                         []byte("<metadata/>"),
		"com/example/lib/maven-metadata.xml":                                      []byte("<metadata><versioning><latest>" + from + "</latest></versioning></metadata>"),
		"com/example/lib/maven-metadata.xml.sha1":                                 []byte("stale"),
	}}

	out, err := b.Retarget(from, to)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"com/example/lib/main-SNAPSHOT/lib-main-20260101.000000-1.jar",
		"com/example/lib/main-SNAPSHOT/lib-main-20260101.000000-1.module",
		"com/example/lib/main-SNAPSHOT/lib-main-20260101.000000-1.pom",
		"com/example/lib/main-SNAPSHOT/lib-main-SNAPSHOT-sources.jar",
		"com/example/lib/maven-metadata.xml",
	}, out.Paths())
	assert.Equal(t, []Coordinate{{GroupID: "com.example", ArtifactID: "lib", Version: to}}, out.Publications())

	pom, _ := out.File("com/example/lib/main-SNAPSHOT/lib-main-20260101.000000-1.pom")
	assert.Equal(t, "<project><version>main-SNAPSHOT</version></project>", string(pom))
	module, _ := out.File("com/example/lib/main-SNAPSHOT/lib-main-20260101.000000-1.module")
	assert.Equal(t, `{"component":{"version":"main-SNAPSHOT"},"files":[{"url":"lib-main-20260101.000000-1.jar"}]}`, string(module))
	metadata, _ := out.File("com/example/lib/maven-metadata.xml")
	assert.Equal(t, "<metadata><versioning><latest>main-SNAPSHOT</latest></versioning></metadata>", string(metadata))

	// the original bundle is unchanged
	_, ok := b.File("com/example/lib/" + from + "/lib-main-abc1234-20260101.000000-1.pom.asc")
	assert.True(t, ok)

	// files of other versions are rejected
	b.Set("com/example/lib/1.0.0/lib-1.0.0.jar", []byte("jar"))
	_, err = b.Retarget(from, to)
	assert.ErrorContains(t, err, "not part of version")
}
