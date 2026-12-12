package mavenrepo

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testCentralPortal serves the publisher api, every status request returns the next of states (the last one repeats).
type testCentralPortal struct {
	t      *testing.T
	states []string
	errors string

	mu             sync.Mutex
	statusRequests int
	publishingType string
	uploaded       map[string][]byte
}

func (p *testCentralPortal) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	assert.Equal(p.t, http.MethodPost, req.Method)
	assert.Equal(p.t, "Bearer "+base64.StdEncoding.EncodeToString([]byte("user:token")), req.Header.Get("Authorization"))

	switch req.URL.Path {
	case "/api/v1/publisher/upload":
		p.publishingType = req.URL.Query().Get("publishingType")
		assert.Equal(p.t, "lib-1.1.0", req.URL.Query().Get("name"))
		p.uploaded = map[string][]byte{}
		file, _, err := req.FormFile("bundle")
		if !assert.NoError(p.t, err) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		content, _ := io.ReadAll(file)
		reader, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
		if !assert.NoError(p.t, err) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		for _, f := range reader.File {
			rc, openErr := f.Open()
			if !assert.NoError(p.t, openErr) {
				continue
			}
			data, _ := io.ReadAll(rc)
			_ = rc.Close()
			p.uploaded[f.Name] = data
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("deployment-1"))
	case "/api/v1/publisher/status":
		assert.Equal(p.t, "deployment-1", req.URL.Query().Get("id"))
		state := p.states[min(p.statusRequests, len(p.states)-1)]
		p.statusRequests++
		body := `{"deploymentId":"deployment-1","deploymentName":"lib","deploymentState":"` + state + `","purls":["pkg:maven/com.example/lib@1.1.0"]`
		if p.errors != "" {
			body += `,"errors":` + p.errors
		}
		_, _ = w.Write([]byte(body + "}"))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func signedTestBundle(t *testing.T) *Bundle {
	b, err := ReadBundle(testBundle(t))
	require.NoError(t, err)
	_, err = b.Sign(".asc", func([]byte) ([]byte, error) { return []byte("signature"), nil })
	require.NoError(t, err)
	b.UpdateChecksums()
	return b
}

func testPortal(server *httptest.Server) CentralPortal {
	return CentralPortal{URL: server.URL + "/ignored/path", Username: "user", Password: "token", PollInterval: time.Millisecond, Timeout: 5 * time.Second}
}

func TestIsCentralPortal(t *testing.T) {
	assert.True(t, IsCentralPortal("https://central.sonatype.com"))
	assert.True(t, IsCentralPortal("https://central.sonatype.com/api/v1/publisher"))
	assert.False(t, IsCentralPortal("https://central.sonatype.com/repository/maven-snapshots/"))
	assert.False(t, IsCentralPortal("https://repo1.maven.org/maven2"))
	assert.False(t, IsCentralPortal(""))
}

func TestCheckCentralSignatures(t *testing.T) {
	b, err := ReadBundle(testBundle(t))
	require.NoError(t, err)
	assert.ErrorContains(t, CheckCentralSignatures(b), "requires a gpg signature")
	assert.NoError(t, CheckCentralSignatures(signedTestBundle(t)))
}

func TestCentralPortalPublishUserManaged(t *testing.T) {
	portal := &testCentralPortal{t: t, states: []string{"PENDING", "VALIDATING", "VALIDATED"}}
	server := httptest.NewServer(portal)
	t.Cleanup(server.Close)

	deployment, err := testPortal(server).Publish(context.Background(), "lib-1.1.0.release.bundle.zip", signedTestBundle(t), CentralPublishingUserManaged, nil)
	require.NoError(t, err)
	assert.Equal(t, "VALIDATED", deployment.State)
	assert.Equal(t, []string{"pkg:maven/com.example/lib@1.1.0"}, deployment.PURLs)
	assert.Equal(t, CentralPublishingUserManaged, portal.publishingType)
	assert.Equal(t, 3, portal.statusRequests)

	// signed files with checksums, no repository metadata
	assert.Equal(t, []byte("jar"), portal.uploaded["com/example/lib/1.1.0/lib-1.1.0.jar"])
	assert.Equal(t, []byte("signature"), portal.uploaded["com/example/lib/1.1.0/lib-1.1.0.jar.asc"])
	assert.Contains(t, portal.uploaded, "com/example/lib/1.1.0/lib-1.1.0.jar.sha1")
	assert.NotContains(t, portal.uploaded, "com/example/lib/maven-metadata.xml")
	assert.NotContains(t, portal.uploaded, "com/example/lib/maven-metadata.xml.sha1")
}

func TestCentralPortalPublishAutomatic(t *testing.T) {
	portal := &testCentralPortal{t: t, states: []string{"VALIDATED", "PUBLISHING"}}
	server := httptest.NewServer(portal)
	t.Cleanup(server.Close)

	deployment, err := testPortal(server).Publish(context.Background(), "lib-1.1.0.release.bundle.zip", signedTestBundle(t), CentralPublishingAutomatic, nil)
	require.NoError(t, err)
	assert.Equal(t, "PUBLISHING", deployment.State)
	assert.Equal(t, CentralPublishingAutomatic, portal.publishingType)
}

func TestCentralPortalPublishFailed(t *testing.T) {
	portal := &testCentralPortal{t: t, states: []string{"VALIDATING", "FAILED"}, errors: `{"pkg:maven/com.example/lib@1.1.0":["License information is missing"]}`}
	server := httptest.NewServer(portal)
	t.Cleanup(server.Close)

	_, err := testPortal(server).Publish(context.Background(), "lib-1.1.0.release.bundle.zip", signedTestBundle(t), CentralPublishingUserManaged, nil)
	assert.ErrorContains(t, err, "License information is missing")
}

func TestCentralPortalTimeout(t *testing.T) {
	portal := &testCentralPortal{t: t, states: []string{"VALIDATING"}}
	server := httptest.NewServer(portal)
	t.Cleanup(server.Close)

	p := testPortal(server)
	p.Timeout = 20 * time.Millisecond
	_, err := p.Publish(context.Background(), "lib-1.1.0.release.bundle.zip", signedTestBundle(t), CentralPublishingUserManaged, nil)
	assert.ErrorContains(t, err, "still VALIDATING")
}

func TestCentralPortalUploadError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("invalid token"))
	}))
	t.Cleanup(server.Close)

	_, err := testPortal(server).Publish(context.Background(), "lib-1.1.0.release.bundle.zip", signedTestBundle(t), CentralPublishingUserManaged, nil)
	assert.ErrorContains(t, err, "status 401: invalid token")
}

func TestCentralDeploymentName(t *testing.T) {
	assert.Equal(t, "lib-1.0.0", CentralDeploymentName("lib-1.0.0.release.bundle.zip"))
	assert.Equal(t, "lib-1.0.0", CentralDeploymentName("lib-1.0.0.bundle.zip"))
	assert.Equal(t, "central-bundle", CentralDeploymentName("central-bundle.release.zip"))
	assert.Equal(t, "bundle", CentralDeploymentName("bundle"))
}
