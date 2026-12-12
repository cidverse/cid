package mavenrepo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// CentralPortalHost is the host of the Maven Central Portal.
const CentralPortalHost = "central.sonatype.com"

// CentralDeploymentsURL is the Portal page that lists the deployments, user managed deployments are published there.
const CentralDeploymentsURL = "https://central.sonatype.com/publishing/deployments"

// Publishing types of the Central Portal: USER_MANAGED waits for a manual publish in the Portal UI.
const (
	CentralPublishingUserManaged = "USER_MANAGED"
	CentralPublishingAutomatic   = "AUTOMATIC"
)

// deployment states of the Central Portal
const (
	centralStateValidated  = "VALIDATED"
	centralStatePublishing = "PUBLISHING"
	centralStatePublished  = "PUBLISHED"
	centralStateFailed     = "FAILED"
)

// IsCentralPortal reports whether the url is the Central Portal publisher API (not its /repository/ snapshot repo).
func IsCentralPortal(repoURL string) bool {
	u, err := url.Parse(repoURL)
	return err == nil && strings.EqualFold(u.Hostname(), CentralPortalHost) && !strings.HasPrefix(u.Path, "/repository/")
}

// CentralPortal uploads bundles with the Central Portal publisher API, authenticated with a Portal user token.
type CentralPortal struct {
	// URL of the Portal, only scheme and host are used.
	URL      string
	Username string
	Password string
	// Client is the HTTP client for all requests, http.DefaultClient when nil.
	Client *http.Client
	// PollInterval between status checks, 5s when zero.
	PollInterval time.Duration
	// Timeout of the validation (and publication of automatic deployments), 15m when zero.
	Timeout time.Duration
}

// CentralDeployment is the status of a Portal deployment.
type CentralDeployment struct {
	ID     string          `json:"deploymentId"`
	Name   string          `json:"deploymentName"`
	State  string          `json:"deploymentState"`
	PURLs  []string        `json:"purls"`
	Errors json.RawMessage `json:"errors,omitempty"`
}

// CheckCentralSignatures fails unless every published file of the bundle has a GPG signature, Maven Central requires them.
func CheckCentralSignatures(b *Bundle) error {
	for _, p := range b.Paths() {
		if !IsPublishedFile(p) {
			continue
		}
		if _, ok := b.files[p+".asc"]; !ok {
			return fmt.Errorf("maven central requires a gpg signature for every file, %s has none (set MAVEN_GPG_SIGN_PRIVATEKEY / MAVEN_GPG_SIGN_PASSWORD)", p)
		}
	}
	return nil
}

// Publish uploads the bundle and waits until the Portal validated it (USER_MANAGED) or started to publish it (AUTOMATIC).
func (p CentralPortal) Publish(ctx context.Context, name string, b *Bundle, publishingType string, log Logger) (CentralDeployment, error) {
	if log == nil {
		log = func(string, string, map[string]interface{}) {}
	}
	id, err := p.Upload(ctx, name, b, publishingType)
	if err != nil {
		return CentralDeployment{}, err
	}
	log("info", "uploaded bundle to the maven central portal, waiting for validation", map[string]interface{}{"deployment": id, "publishing_type": publishingType})
	return p.Wait(ctx, id, publishingType, log)
}

// CentralDeploymentName returns the bundle file name without its bundle suffix (`lib-1.0.0.release.bundle.zip` → `lib-1.0.0`).
func CentralDeploymentName(file string) string {
	for _, suffix := range []string{".release.bundle.zip", ".bundle.zip", ".release.zip", ".zip"} {
		if base, ok := strings.CutSuffix(file, suffix); ok && base != "" {
			return base
		}
	}
	return file
}

// Upload uploads the bundle without repository metadata (the Portal creates it) and returns the deployment id.
func (p CentralPortal) Upload(ctx context.Context, name string, b *Bundle, publishingType string) (string, error) {
	upload := &Bundle{files: map[string][]byte{}}
	for _, f := range b.Paths() {
		if !IsMetadata(owner(f)) {
			upload.files[f] = b.files[f]
		}
	}
	content, err := upload.Zip()
	if err != nil {
		return "", err
	}

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("bundle", name)
	if err != nil {
		return "", err
	}
	if _, err = part.Write(content); err != nil {
		return "", err
	}
	if err = w.Close(); err != nil {
		return "", err
	}

	endpoint, err := p.endpoint("/api/v1/publisher/upload", url.Values{"name": {CentralDeploymentName(name)}, "publishingType": {publishingType}})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	response, err := p.do(req)
	if err != nil {
		return "", fmt.Errorf("failed to upload %s to the maven central portal: %w", name, err)
	}
	id := strings.TrimSpace(string(response))
	if id == "" {
		return "", fmt.Errorf("maven central portal returned no deployment id for %s", name)
	}
	return id, nil
}

// Status returns the current status of a deployment.
func (p CentralPortal) Status(ctx context.Context, id string) (CentralDeployment, error) {
	endpoint, err := p.endpoint("/api/v1/publisher/status", url.Values{"id": {id}})
	if err != nil {
		return CentralDeployment{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return CentralDeployment{}, err
	}
	response, err := p.do(req)
	if err != nil {
		return CentralDeployment{}, fmt.Errorf("failed to query maven central deployment %s: %w", id, err)
	}
	var deployment CentralDeployment
	if err = json.Unmarshal(response, &deployment); err != nil {
		return CentralDeployment{}, fmt.Errorf("failed to parse maven central deployment %s: %w", id, err)
	}
	return deployment, nil
}

// Wait polls the deployment until it is validated (USER_MANAGED), publishing (AUTOMATIC) or failed.
func (p CentralPortal) Wait(ctx context.Context, id string, publishingType string, log Logger) (CentralDeployment, error) {
	interval, timeout := p.PollInterval, p.Timeout
	if interval == 0 {
		interval = 5 * time.Second
	}
	if timeout == 0 {
		timeout = 15 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	state := ""
	for {
		deployment, err := p.Status(ctx, id)
		if err != nil {
			if ctx.Err() != nil {
				return deployment, fmt.Errorf("maven central deployment %s still %s after %s: %w", id, state, timeout, ctx.Err())
			}
			return deployment, err
		}
		if deployment.State != state {
			state = deployment.State
			log("info", "maven central deployment state", map[string]interface{}{"deployment": id, "state": state})
		}
		switch deployment.State {
		case centralStateFailed:
			return deployment, fmt.Errorf("maven central rejected deployment %s: %s", id, string(deployment.Errors))
		case centralStateValidated:
			if publishingType != CentralPublishingAutomatic {
				return deployment, nil
			}
		case centralStatePublishing, centralStatePublished:
			return deployment, nil
		}

		select {
		case <-ctx.Done():
			return deployment, fmt.Errorf("maven central deployment %s still %s after %s: %w", id, state, timeout, ctx.Err())
		case <-time.After(interval):
		}
	}
}

func (p CentralPortal) endpoint(path string, query url.Values) (string, error) {
	u, err := url.Parse(p.URL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("invalid maven central portal url %q", p.URL)
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: path, RawQuery: query.Encode()}).String(), nil
}

// do sends the request with the user token as bearer token and returns the body of a 2xx response.
func (p CentralPortal) do(req *http.Request) ([]byte, error) {
	if p.Username == "" || p.Password == "" {
		return nil, fmt.Errorf("a maven central portal user token (username and password) is required")
	}
	req.Header.Set("Authorization", "Bearer "+base64.StdEncoding.EncodeToString([]byte(p.Username+":"+p.Password)))

	client := p.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		if len(body) > maxErrorBody {
			body = body[:maxErrorBody]
		}
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}
