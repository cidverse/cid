package sbom

import (
	"net/url"
	"sort"
	"strings"
)

// locationQualifiers describe where a package was fetched from, not what it is, tools set them inconsistently.
var locationQualifiers = map[string]bool{
	"repository_url": true,
	"download_url":   true,
	"vcs_url":        true,
	"file_name":      true,
	"checksum":       true,
	// tool specific, not part of the package identity: cyclonedx-gradle-plugin's gradle project path
	"project_path": true,
}

// defaultQualifiers are qualifier values that equal the type's default and are omitted by some tools,
// e.g. cyclonedx-maven-plugin writes `?type=jar`, syft does not.
var defaultQualifiers = map[string]map[string]string{
	"maven": {"type": "jar"},
}

// lowercaseTypes are purl types whose namespace and name are case-insensitive (purl spec).
var lowercaseTypes = map[string]bool{
	"npm":       true,
	"pypi":      true,
	"github":    true,
	"bitbucket": true,
	"golang":    true,
	"composer":  true,
	"deb":       true,
	"apk":       true,
	"hex":       true,
}

// NormalizePURL returns the identity key of a package url: lowercase type, case folding where the purl spec says so,
// pypi name normalization, sorted qualifiers without location and default qualifiers. Two tools describing the same
// package produce the same key. ok is false if the input is not a purl.
func NormalizePURL(purl string) (key string, ok bool) {
	rest, found := strings.CutPrefix(strings.TrimSpace(purl), "pkg:")
	if !found {
		return "", false
	}
	rest = strings.TrimLeft(rest, "/")

	// subpath and qualifiers
	subpath := ""
	if i := strings.Index(rest, "#"); i >= 0 {
		subpath = strings.Trim(rest[i+1:], "/")
		rest = rest[:i]
	}
	rawQualifiers := ""
	if i := strings.Index(rest, "?"); i >= 0 {
		rawQualifiers = rest[i+1:]
		rest = rest[:i]
	}

	// version: the last '@' after the last '/', so npm scopes (`%40scope` / `@scope`) in the namespace are kept
	version := ""
	if i := strings.LastIndex(rest, "@"); i >= 0 && i > strings.LastIndex(rest, "/") {
		version = rest[i+1:]
		rest = rest[:i]
	}

	typ, path, found := strings.Cut(rest, "/")
	if !found || typ == "" || path == "" {
		return "", false
	}
	typ = strings.ToLower(typ)

	segments := strings.Split(strings.Trim(path, "/"), "/")
	for i, segment := range segments {
		if unescaped, err := url.PathUnescape(segment); err == nil {
			segment = unescaped
		}
		if lowercaseTypes[typ] {
			segment = strings.ToLower(segment)
		}
		segments[i] = segment
	}
	if typ == "pypi" {
		last := len(segments) - 1
		segments[last] = strings.ReplaceAll(segments[last], "_", "-")
	}
	if unescaped, err := url.PathUnescape(version); err == nil {
		version = unescaped
	}

	// qualifiers
	var qualifiers []string
	for _, pair := range strings.Split(rawQualifiers, "&") {
		if pair == "" {
			continue
		}
		k, v, _ := strings.Cut(pair, "=")
		k = strings.ToLower(k)
		if unescaped, err := url.QueryUnescape(v); err == nil {
			v = unescaped
		}
		if v == "" || locationQualifiers[k] || defaultQualifiers[typ][k] == v {
			continue
		}
		qualifiers = append(qualifiers, k+"="+v)
	}
	sort.Strings(qualifiers)

	var b strings.Builder
	b.WriteString("pkg:")
	b.WriteString(typ)
	b.WriteString("/")
	b.WriteString(strings.Join(segments, "/"))
	if version != "" {
		b.WriteString("@")
		b.WriteString(version)
	}
	if len(qualifiers) > 0 {
		b.WriteString("?")
		b.WriteString(strings.Join(qualifiers, "&"))
	}
	if subpath != "" {
		b.WriteString("#")
		b.WriteString(subpath)
	}
	return b.String(), true
}

// ComponentKey returns the identity key of a CycloneDX component: the normalized purl, or `name:<group>/<name>@<version>`
// for components without a purl. Empty if the component has no name.
func ComponentKey(c CdxComponent) string {
	if key, ok := NormalizePURL(c.PURL); ok {
		return key
	}
	if c.Name == "" {
		return ""
	}
	key := "name:"
	if c.Group != "" {
		key += c.Group + "/"
	}
	key += c.Name
	if c.Version != "" {
		key += "@" + c.Version
	}
	return key
}

// PURLRepository returns the purl's `repository_url` qualifier, normalized for comparison (lowercase scheme and host,
// no trailing slash), empty if the purl has none. The identity key (NormalizePURL) ignores it, so a package matches
// across tools that do and don't report a repository; two different repositories for one package are a conflict.
func PURLRepository(purl string) string {
	_, rest, found := strings.Cut(purl, "?")
	if !found {
		return ""
	}
	rest, _, _ = strings.Cut(rest, "#")
	for _, pair := range strings.Split(rest, "&") {
		k, v, _ := strings.Cut(pair, "=")
		if strings.ToLower(k) != "repository_url" || v == "" {
			continue
		}
		if unescaped, err := url.QueryUnescape(v); err == nil {
			v = unescaped
		}
		v = strings.TrimRight(v, "/")
		if u, err := url.Parse(v); err == nil && u.Host != "" {
			u.Scheme = strings.ToLower(u.Scheme)
			u.Host = strings.ToLower(u.Host)
			v = strings.TrimRight(u.String(), "/")
		}
		return v
	}
	return ""
}
