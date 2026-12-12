package mavenrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// maxRedirects is the number of redirects followed per request.
const maxRedirects = 10

// maxErrorBody is the number of response body bytes included in upload errors.
const maxErrorBody = 512

// Repository is a maven repository that accepts deploys via HTTP PUT (Nexus, Reposilite, Artifactory, GitLab and
// GitHub Packages, ...). Authentication uses an HTTP header when HeaderName is set, basic auth when a username or
// password is set.
type Repository struct {
	URL         string
	Username    string
	Password    string
	HeaderName  string
	HeaderValue string
	// Client is the HTTP client for all requests, http.DefaultClient when nil.
	Client *http.Client
}

// Logger receives progress messages of Deploy.
type Logger func(level string, message string, fields map[string]interface{})

// DeployResult lists the repository paths uploaded and skipped (already present with the same content) by Deploy.
type DeployResult struct {
	Uploaded []string
	Skipped  []string
}

// Deploy uploads every file of the bundle. Order: publication files with their signatures / checksums, then the poms,
// then the metadata, so a version listed in the metadata is complete. Metadata is merged into the repository's
// current metadata (MergeMetadata) and uploaded with fresh checksums.
//
// Reruns are safe: a file that already exists with the same content is skipped, existing signatures (and their
// checksums) are kept as signatures differ on every run, any other existing file with different content fails the
// deploy, release repositories reject redeploys. Metadata that exists but can't be read (any status but 200 / 404 / 410)
// fails the deploy instead of being replaced. A rejected sha256 / sha512 checksum only logs a warning.
func (r Repository) Deploy(ctx context.Context, b *Bundle, now time.Time, log Logger) (DeployResult, error) {
	if log == nil {
		log = func(string, string, map[string]interface{}) {}
	}
	var result DeployResult

	var files, metadata []string
	for _, p := range b.Paths() {
		switch {
		case IsMetadata(owner(p)):
			if IsMetadata(p) {
				metadata = append(metadata, p)
			}
			// checksums / signatures of bundled metadata are replaced by the ones of the merged metadata
		default:
			files = append(files, p)
		}
	}
	slices.SortStableFunc(files, func(a, b string) int { return deployRank(a) - deployRank(b) })
	// version level metadata first
	slices.SortStableFunc(metadata, func(a, b string) int { return strings.Count(b, "/") - strings.Count(a, "/") })

	for _, p := range files {
		content, _ := b.File(p)
		skipped, err := r.uploadOnce(ctx, p, content)
		if err != nil && optionalChecksum(p) {
			log("warn", "repository rejected optional checksum, skipping", map[string]interface{}{"path": p, "error": err.Error()})
			result.Skipped = append(result.Skipped, p)
			continue
		}
		if err != nil {
			return result, err
		}
		if skipped {
			result.Skipped = append(result.Skipped, p)
			log("debug", "file already in repository, skipping", map[string]interface{}{"path": p})
			continue
		}
		result.Uploaded = append(result.Uploaded, p)
		log("debug", "uploaded file", map[string]interface{}{"path": p})
	}

	for _, p := range metadata {
		local, _ := b.File(p)
		remote, status, err := r.get(ctx, p)
		if err != nil {
			return result, err
		}
		switch status {
		case http.StatusOK:
		case http.StatusNotFound, http.StatusGone:
			remote = nil // first version of the artifact
		default:
			// never overwrite metadata that can't be read, its versions would be lost
			return result, fmt.Errorf("failed to fetch %s: status %d", p, status)
		}
		merged, err := MergeMetadata(remote, local, now)
		if err != nil {
			return result, fmt.Errorf("failed to merge %s: %w", p, err)
		}
		if err = r.put(ctx, p, merged); err != nil {
			return result, err
		}
		result.Uploaded = append(result.Uploaded, p)
		for _, ext := range ChecksumExtensions {
			if err = r.put(ctx, p+ext, []byte(Checksums(merged)[ext])); err != nil {
				if optionalChecksum(p + ext) {
					log("warn", "repository rejected optional checksum, skipping", map[string]interface{}{"path": p + ext, "error": err.Error()})
					continue
				}
				return result, err
			}
			result.Uploaded = append(result.Uploaded, p+ext)
		}
		log("debug", "updated repository metadata", map[string]interface{}{"path": p})
	}

	return result, nil
}

// optionalChecksums are checksum files a repository may reject (e.g. older Nexus versions), like gradle a rejected
// upload only warns. md5 and sha1 are required by every repository.
var optionalChecksums = []string{".sha256", ".sha512"}

func optionalChecksum(p string) bool {
	return hasAnySuffix(p, optionalChecksums)
}

// deployRank orders the upload: publication files first, poms after them (a pom makes a version resolvable).
func deployRank(p string) int {
	if strings.HasSuffix(owner(p), ".pom") {
		return 1
	}
	return 0
}

// uploadOnce uploads the file unless it already exists, returns true when it was skipped.
func (r Repository) uploadOnce(ctx context.Context, p string, content []byte) (bool, error) {
	existing, status, err := r.get(ctx, p)
	if err != nil {
		return false, err
	}
	// repositories answer missing files with 404, some with other client errors (e.g. 400 / 401 on GitHub Packages), every non-200 is treated as missing
	if status == http.StatusOK {
		switch {
		case IsSignature(strings.TrimSuffix(p, checksumExtension(p))):
			return true, nil
		case bytes.Equal(existing, content):
			return true, nil
		case IsChecksum(p) && sameChecksum(existing, content):
			return true, nil
		default:
			return false, fmt.Errorf("%s already exists in the repository with different content", p)
		}
	}

	return false, r.put(ctx, p, content)
}

func (r Repository) get(ctx context.Context, p string) ([]byte, int, error) {
	req, err := r.request(ctx, http.MethodGet, p, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := r.client().Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to fetch %s: %w", p, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, resp.StatusCode, nil
	}
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to fetch %s: %w", p, err)
	}
	return content, resp.StatusCode, nil
}

func (r Repository) put(ctx context.Context, p string, content []byte) error {
	req, err := r.request(ctx, http.MethodPut, p, content)
	if err != nil {
		return err
	}
	resp, err := r.client().Do(req)
	if err != nil {
		return fmt.Errorf("failed to upload %s: %w", p, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		return fmt.Errorf("failed to upload %s: status %d: %s", p, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

func (r Repository) request(ctx context.Context, method string, p string, content []byte) (*http.Request, error) {
	target, err := r.fileURL(p)
	if err != nil {
		return nil, err
	}
	var body io.Reader
	if content != nil {
		body = bytes.NewReader(content)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create request for %s: %w", p, err)
	}
	if content != nil {
		req.ContentLength = int64(len(content))
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	if r.HeaderName != "" {
		req.Header.Set(r.HeaderName, r.HeaderValue)
	} else if r.Username != "" || r.Password != "" {
		req.SetBasicAuth(r.Username, r.Password)
	}
	return req, nil
}

func (r Repository) fileURL(p string) (string, error) {
	base, err := url.Parse(strings.TrimSuffix(r.URL, "/"))
	if err != nil {
		return "", fmt.Errorf("invalid maven repository url: %w", err)
	}
	if base.Scheme != "http" && base.Scheme != "https" {
		return "", fmt.Errorf("unsupported maven repository url scheme %q, only http and https are supported", base.Scheme)
	}
	return base.JoinPath(strings.Split(p, "/")...).String(), nil
}

// client returns the HTTP client with checkRedirect, so credentials never follow a redirect to another host.
func (r Repository) client() *http.Client {
	c := http.Client{}
	if r.Client != nil {
		c = *r.Client
	}
	c.CheckRedirect = r.checkRedirect
	return &c
}

// checkRedirect removes the credentials from a redirect that leaves the repository's scheme and host, e.g. a download
// redirected to object storage with a signed URL. Go only removes Authorization and Cookie, not a custom auth header.
func (r Repository) checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("stopped after 10 redirects")
	}
	if req.URL.Scheme != via[0].URL.Scheme || req.URL.Host != via[0].URL.Host {
		if r.HeaderName != "" {
			req.Header.Del(r.HeaderName)
		}
		req.Header.Del("Authorization")
	}
	return nil
}

func checksumExtension(p string) string {
	for _, ext := range ChecksumExtensions {
		if strings.HasSuffix(p, ext) {
			return ext
		}
	}
	return ""
}

// sameChecksum compares checksum files by their first field, repositories may append the file name (`<hash>  <file>`).
func sameChecksum(a, b []byte) bool {
	fa, fb := strings.Fields(string(a)), strings.Fields(string(b))
	return len(fa) > 0 && len(fb) > 0 && strings.EqualFold(fa[0], fb[0])
}
