package virustotal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

const (
	// DefaultBaseURL is the VirusTotal API v3 endpoint
	DefaultBaseURL = "https://www.virustotal.com/api/v3"
	// directUploadLimit is the largest file POST /files accepts, larger files need an upload url (up to 650 MB)
	directUploadLimit = 32 * 1024 * 1024
	// maxErrorBody is the number of response body bytes included in errors
	maxErrorBody = 512
)

// ErrNotFound is returned by FileReport for files VirusTotal doesn't know
var ErrNotFound = errors.New("file not found on virustotal")

// Stats are the per-category engine counts of an analysis
type Stats struct {
	Malicious        int `json:"malicious"`
	Suspicious       int `json:"suspicious"`
	Undetected       int `json:"undetected"`
	Harmless         int `json:"harmless"`
	Timeout          int `json:"timeout"`
	ConfirmedTimeout int `json:"confirmed-timeout"`
	TypeUnsupported  int `json:"type-unsupported"`
	Failure          int `json:"failure"`
}

// EngineResult is the verdict of a single engine
type EngineResult struct {
	Category   string `json:"category"`
	EngineName string `json:"engine_name"`
	Result     string `json:"result"`
}

// Report is a completed analysis of a file
type Report struct {
	SHA256  string                  `json:"sha256"`
	Stats   Stats                   `json:"stats"`
	Results map[string]EngineResult `json:"results,omitempty"`
}

// Detections returns the engine results flagged malicious or suspicious
func (r Report) Detections() []EngineResult {
	var detections []EngineResult
	for _, res := range r.Results {
		if res.Category == "malicious" || res.Category == "suspicious" {
			detections = append(detections, res)
		}
	}
	return detections
}

// GUILink returns the VirusTotal web page of the file
func GUILink(sha256 string) string {
	return "https://www.virustotal.com/gui/file/" + sha256
}

// Client is a minimal VirusTotal API v3 client
type Client struct {
	APIKey  string
	BaseURL string
	// Client is the HTTP client for all requests, http.DefaultClient when nil
	Client *http.Client
	// PollInterval is the wait between analysis status requests (default 30s, public keys allow 4 requests / minute)
	PollInterval time.Duration
	// RateLimitWait is the wait after a 429 response before retrying (default 60s)
	RateLimitWait time.Duration
}

func (c Client) baseURL() string {
	if c.BaseURL != "" {
		return c.BaseURL
	}
	return DefaultBaseURL
}

func (c Client) httpClient() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return http.DefaultClient
}

// FileReport returns the latest analysis of the file with the given sha256, ErrNotFound if it was never analyzed
func (c Client) FileReport(ctx context.Context, sha256 string) (Report, error) {
	var resp struct {
		Data struct {
			Attributes struct {
				Stats   Stats                   `json:"last_analysis_stats"`
				Results map[string]EngineResult `json:"last_analysis_results"`
				Date    int64                   `json:"last_analysis_date"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := c.getJSON(ctx, c.baseURL()+"/files/"+url.PathEscape(sha256), &resp); err != nil {
		return Report{}, err
	}
	// known but not analyzed yet (e.g. an upload still queued)
	if resp.Data.Attributes.Date == 0 {
		return Report{}, ErrNotFound
	}
	return Report{SHA256: sha256, Stats: resp.Data.Attributes.Stats, Results: resp.Data.Attributes.Results}, nil
}

// Upload submits the file for analysis and returns the analysis id
func (c Client) Upload(ctx context.Context, file string) (string, error) {
	info, err := os.Stat(file)
	if err != nil {
		return "", err
	}

	target := c.baseURL() + "/files"
	if info.Size() > directUploadLimit {
		var resp struct {
			Data string `json:"data"`
		}
		if err = c.getJSON(ctx, c.baseURL()+"/files/upload_url", &resp); err != nil {
			return "", fmt.Errorf("failed to request upload url: %w", err)
		}
		if err = c.sameHost(resp.Data); err != nil {
			return "", err
		}
		target = resp.Data
	}

	var resp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	err = c.withRateLimit(ctx, func() (*http.Response, error) {
		return c.postFile(ctx, target, file)
	}, &resp)
	if err != nil {
		return "", fmt.Errorf("failed to upload %s: %w", filepath.Base(file), err)
	}
	if resp.Data.ID == "" {
		return "", fmt.Errorf("upload of %s returned no analysis id", filepath.Base(file))
	}
	return resp.Data.ID, nil
}

// WaitForAnalysis polls the analysis until it is completed or the context ends
func (c Client) WaitForAnalysis(ctx context.Context, analysisID string) (Report, error) {
	interval := c.PollInterval
	if interval == 0 {
		interval = 30 * time.Second
	}
	for {
		var resp struct {
			Data struct {
				Attributes struct {
					Status  string                  `json:"status"`
					Stats   Stats                   `json:"stats"`
					Results map[string]EngineResult `json:"results"`
				} `json:"attributes"`
			} `json:"data"`
			Meta struct {
				FileInfo struct {
					SHA256 string `json:"sha256"`
				} `json:"file_info"`
			} `json:"meta"`
		}
		if err := c.getJSON(ctx, c.baseURL()+"/analyses/"+url.PathEscape(analysisID), &resp); err != nil {
			return Report{}, err
		}
		if resp.Data.Attributes.Status == "completed" {
			return Report{SHA256: resp.Meta.FileInfo.SHA256, Stats: resp.Data.Attributes.Stats, Results: resp.Data.Attributes.Results}, nil
		}
		if err := sleep(ctx, interval); err != nil {
			return Report{}, fmt.Errorf("analysis %s not completed: %w", analysisID, err)
		}
	}
}

// sameHost rejects upload urls on other hosts, the api key must only be sent to virustotal
func (c Client) sameHost(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid upload url: %w", err)
	}
	base, err := url.Parse(c.baseURL())
	if err != nil {
		return err
	}
	if u.Scheme != base.Scheme || u.Host != base.Host {
		return fmt.Errorf("upload url host %s does not match %s", u.Host, base.Host)
	}
	return nil
}

func (c Client) getJSON(ctx context.Context, target string, out any) error {
	return c.withRateLimit(ctx, func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("x-apikey", c.APIKey)
		req.Header.Set("Accept", "application/json")
		return c.httpClient().Do(req)
	}, out)
}

// postFile streams the file as multipart form field "file"
func (c Client) postFile(ctx context.Context, target string, file string) (*http.Response, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		defer f.Close()
		part, err := mw.CreateFormFile("file", filepath.Base(file))
		if err == nil {
			_, err = io.Copy(part, f)
		}
		if err == nil {
			err = mw.Close()
		}
		pw.CloseWithError(err)
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, pr)
	if err != nil {
		_ = pr.Close()
		return nil, err
	}
	req.Header.Set("x-apikey", c.APIKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return c.httpClient().Do(req)
}

// withRateLimit runs the request, retries on 429 and decodes a 200 response into out
func (c Client) withRateLimit(ctx context.Context, do func() (*http.Response, error), out any) error {
	wait := c.RateLimitWait
	if wait == 0 {
		wait = 60 * time.Second
	}
	for attempt := 0; ; attempt++ {
		resp, err := do()
		if err != nil {
			return err
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return err
		}

		switch {
		case resp.StatusCode == http.StatusOK:
			return json.Unmarshal(body, out)
		case resp.StatusCode == http.StatusNotFound:
			return ErrNotFound
		case resp.StatusCode == http.StatusTooManyRequests && attempt < 5:
			if err = sleep(ctx, wait); err != nil {
				return err
			}
		default:
			if len(body) > maxErrorBody {
				body = body[:maxErrorBody]
			}
			return fmt.Errorf("virustotal returned %s: %s", resp.Status, body)
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
