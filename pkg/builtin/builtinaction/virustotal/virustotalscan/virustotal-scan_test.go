package virustotalscan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/malwarescan"
	"github.com/cidverse/cid/pkg/lib/virustotal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func sha(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// fakeVirusTotal knows the file "known", analyses uploads after one poll and flags content starting with "evil"
func fakeVirusTotal(t *testing.T) (*httptest.Server, *atomic.Int32) {
	var uploads atomic.Int32
	uploaded := map[string]string{} // analysis id -> content
	known := sha("known")
	rateLimited := false

	stats := func(content string) map[string]any {
		if strings.HasPrefix(content, "evil") {
			return map[string]any{"malicious": 5, "undetected": 60}
		}
		return map[string]any{"malicious": 0, "undetected": 65}
	}
	results := func(content string) map[string]any {
		if strings.HasPrefix(content, "evil") {
			return map[string]any{"EngineA": map[string]any{"category": "malicious", "engine_name": "EngineA", "result": "Trojan"}}
		}
		return map[string]any{}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v3/files/{id}", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "test-key", r.Header.Get("x-apikey"))
		// first request is rate limited to exercise the retry
		if !rateLimited {
			rateLimited = true
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if r.PathValue("id") != known {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"attributes": map[string]any{
			"last_analysis_date":    1,
			"last_analysis_stats":   stats("known"),
			"last_analysis_results": results("known"),
		}}})
	})
	mux.HandleFunc("POST /api/v3/files", func(w http.ResponseWriter, r *http.Request) {
		f, _, err := r.FormFile("file")
		require.NoError(t, err)
		content, _ := io.ReadAll(f)
		id := fmt.Sprintf("analysis-%d", uploads.Add(1))
		uploaded[id] = string(content)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"type": "analysis", "id": id}})
	})
	polled := map[string]bool{}
	mux.HandleFunc("GET /api/v3/analyses/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		content := uploaded[id]
		status := "queued"
		if polled[id] {
			status = "completed"
		}
		polled[id] = true
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{"attributes": map[string]any{"status": status, "stats": stats(content), "results": results(content)}},
			"meta": map[string]any{"file_info": map[string]any{"sha256": sha(content)}},
		})
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server, &uploads
}

func setup(t *testing.T, files map[string]string, env map[string]string) (*actionsdk.MockSDKClient, map[string]actionsdk.ArtifactUploadRequest) {
	tmpDir := t.TempDir()
	data := common.TestProjectData()
	data.Config.TempDir = tmpDir
	data.Env = env

	sdk := common.TestSetup(t)
	sdk.On("ProjectExecutionContextV1").Return(data, nil)

	var artifacts []*actionsdk.Artifact
	for name, content := range files {
		id := "app|binary|" + name
		artifacts = append(artifacts, &actionsdk.Artifact{ArtifactID: id, Module: "app", Name: name, Type: "binary"})
		file := filepath.Join(tmpDir, name)
		c := content
		sdk.On("ArtifactDownloadV1", actionsdk.ArtifactDownloadRequest{ID: id, TargetFile: file}).Run(func(_ mock.Arguments) {
			require.NoError(t, os.WriteFile(file, []byte(c), 0600))
		}).Return(&actionsdk.ArtifactDownloadResult{Path: file}, nil).Maybe()
	}
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: `artifact_type == "binary"`}).Return(artifacts, nil).Maybe()

	uploads := map[string]actionsdk.ArtifactUploadRequest{}
	sdk.On("ArtifactUploadV1", mock.MatchedBy(func(req actionsdk.ArtifactUploadRequest) bool {
		uploads[filepath.Base(req.File)] = req
		return true
	})).Return("", "hash", nil).Maybe()
	return sdk, uploads
}

func client(server *httptest.Server) *virustotal.Client {
	return &virustotal.Client{BaseURL: server.URL + "/api/v3", PollInterval: time.Millisecond, RateLimitWait: time.Millisecond}
}

func TestVirusTotalScan(t *testing.T) {
	server, uploadCount := fakeVirusTotal(t)
	sdk, uploads := setup(t, map[string]string{"linux_amd64": "clean binary", "darwin_arm64": "known"}, map[string]string{"VIRUSTOTAL_API_KEY": "test-key"})

	require.NoError(t, Action{Sdk: sdk, Client: client(server)}.Execute())
	assert.Equal(t, int32(1), uploadCount.Load(), "known file must not be uploaded again")

	req, ok := uploads["virustotal.malware-scan.json"]
	require.True(t, ok)
	assert.Equal(t, "report", req.Type)
	assert.Equal(t, "malware-scan", req.Format)
	assert.Equal(t, "root", req.Module)
	var report malwarescan.Report
	require.NoError(t, json.Unmarshal(req.ContentBytes, &report))
	assert.Equal(t, Scanner, report.Scanner)
	assert.False(t, report.ScannedAt.IsZero())
	require.Len(t, report.Results, 2)
	for _, r := range report.Results {
		assert.Equal(t, "https://www.virustotal.com/gui/file/"+r.SHA256, r.Link)
		assert.Equal(t, malwarescan.VerdictClean, r.Verdict)
		require.NotNil(t, r.Stats)
		assert.Equal(t, 0, r.Stats.Malicious)
	}
}

func TestVirusTotalScanMalicious(t *testing.T) {
	server, _ := fakeVirusTotal(t)
	sdk, uploads := setup(t, map[string]string{"linux_amd64": "evil binary"}, map[string]string{"VIRUSTOTAL_API_KEY": "test-key"})

	err := Action{Sdk: sdk, Client: client(server)}.Execute()
	require.ErrorContains(t, err, "linux_amd64 (5 malicious)")

	var report malwarescan.Report
	require.NoError(t, json.Unmarshal(uploads["virustotal.malware-scan.json"].ContentBytes, &report))
	require.Len(t, report.Results, 1)
	assert.Equal(t, malwarescan.VerdictMalicious, report.Results[0].Verdict)
	assert.Equal(t, []malwarescan.Detection{{Engine: "EngineA", Category: "malicious", Result: "Trojan"}}, report.Results[0].Detections)
}

func TestVirusTotalScanThreshold(t *testing.T) {
	server, _ := fakeVirusTotal(t)
	sdk, uploads := setup(t, map[string]string{"linux_amd64": "evil binary"}, map[string]string{"VIRUSTOTAL_API_KEY": "test-key", "VIRUSTOTAL_MAX_MALICIOUS": "5"})

	require.NoError(t, Action{Sdk: sdk, Client: client(server)}.Execute())
	var report malwarescan.Report
	require.NoError(t, json.Unmarshal(uploads["virustotal.malware-scan.json"].ContentBytes, &report))
	assert.Equal(t, malwarescan.VerdictSuspicious, report.Results[0].Verdict, "detections below the threshold are suspicious")
}

func TestVirusTotalScanWithoutKey(t *testing.T) {
	sdk, _ := setup(t, map[string]string{"linux_amd64": "clean"}, map[string]string{})

	require.NoError(t, Action{Sdk: sdk}.Execute())
	sdk.AssertNotCalled(t, "ArtifactListV1", mock.Anything)
}

func TestVerdict(t *testing.T) {
	assert.Equal(t, malwarescan.VerdictClean, verdict(malwarescan.Stats{Undetected: 70}, 2))
	assert.Equal(t, malwarescan.VerdictSuspicious, verdict(malwarescan.Stats{Malicious: 2, Undetected: 68}, 2))
	assert.Equal(t, malwarescan.VerdictSuspicious, verdict(malwarescan.Stats{Suspicious: 1, Undetected: 69}, 2))
	assert.Equal(t, malwarescan.VerdictMalicious, verdict(malwarescan.Stats{Malicious: 3, Undetected: 67}, 2))
	assert.Equal(t, malwarescan.VerdictUnknown, verdict(malwarescan.Stats{}, 2))
}
