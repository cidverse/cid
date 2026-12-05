package sbom

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// FormatSyftJSON is syft's native JSON format (https://github.com/anchore/syft/tree/main/schema/json), an input format
// of the merge besides CycloneDX: it keeps everything syft knows (package metadata, locations, file digests), which its
// CycloneDX encoder partly drops (e.g. the commit a GitHub Action is pinned to).
const FormatSyftJSON = "syft-json"

// pinnedRef matches a `uses` value pinned to a full commit: `<owner>/<repo>[/<path>]@<sha1 or sha256>`.
var pinnedRef = regexp.MustCompile(`^[^@\s]+@([0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)

// syftDocument is the part of syft's JSON format (schema 16.x) the merge reads.
type syftDocument struct {
	Artifacts []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Version   string `json:"version"`
		Type      string `json:"type"`
		FoundBy   string `json:"foundBy"`
		Locations []struct {
			Path string `json:"path"`
		} `json:"locations"`
		Licenses []struct {
			Value          string   `json:"value"`
			SPDXExpression string   `json:"spdxExpression"`
			URLs           []string `json:"urls"`
		} `json:"licenses"`
		Language string `json:"language"`
		CPEs     []struct {
			CPE string `json:"cpe"`
		} `json:"cpes"`
		PURL         string `json:"purl"`
		MetadataType string `json:"metadataType"`
		// Metadata has one of ~70 shapes, decoded by metadataType (syftJavaArchive, syftGithubActionsUse)
		Metadata json.RawMessage `json:"metadata"`
	} `json:"artifacts"`
	ArtifactRelationships []struct {
		Parent string `json:"parent"`
		Child  string `json:"child"`
		Type   string `json:"type"`
	} `json:"artifactRelationships"`
	Files []struct {
		ID       string `json:"id"`
		Location struct {
			Path string `json:"path"`
		} `json:"location"`
		Digests []syftDigest `json:"digests"`
	} `json:"files"`
	Source struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"source"`
	Descriptor struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"descriptor"`
}

// syftJavaArchive is the part of the `java-archive` metadata the merge reads.
type syftJavaArchive struct {
	VirtualPath string       `json:"virtualPath"`
	Digest      []syftDigest `json:"digest"`
	PomProject  *struct {
		Description string `json:"description"`
		URL         string `json:"url"`
	} `json:"pomProject"`
}

// syftGithubActionsUse is the `github-actions-use-statement` metadata: the full `uses` value, e.g. `actions/checkout@<sha>`.
type syftGithubActionsUse struct {
	Value string `json:"value"`
}

// decodeMetadata decodes package metadata of the given type prefix into v, false if the type differs or it doesn't fit
// (an unknown shape never fails the document).
func decodeMetadata(metadataType string, raw json.RawMessage, prefix string, v any) bool {
	return strings.HasPrefix(metadataType, prefix) && len(raw) > 0 && json.Unmarshal(raw, v) == nil
}

type syftDigest struct {
	Algorithm string `json:"algorithm"`
	Value     string `json:"value"`
}

func parseSyftJSON(content []byte) (*syftDocument, error) {
	var doc syftDocument
	if err := json.Unmarshal(content, &doc); err != nil {
		return nil, fmt.Errorf("failed to parse syft-json document: %w", err)
	}
	if doc.Descriptor.Name != "syft" {
		return nil, fmt.Errorf("not a syft-json document (descriptor %q)", doc.Descriptor.Name)
	}
	return &doc, nil
}

// SyftJSONToCycloneDX translates a syft-json document into the CycloneDX model the merge works on, with the fields
// syft's own CycloneDX encoder writes (`syft:package:*`, `syft:location:<n>:path`, `syft:metadata:virtualPath`,
// `syft:cpe23` properties), so the same rules apply to both:
//   - the scanned source becomes the subject (no purl: the merge's root), syft the tool
//   - every package a component (CPEs, licenses, the java archive digest as hashes, pom description / url)
//   - every file with digests a `file` component, its path relative to the scanned source
//   - `dependency-of` relationships the dependency graph (other relationship types are ignored, as by syft's encoder)
func SyftJSONToCycloneDX(content []byte) (*CdxBOM, error) {
	doc, err := parseSyftJSON(content)
	if err != nil {
		return nil, err
	}

	bom := &CdxBOM{
		BOMFormat: "CycloneDX",
		Metadata: &CdxMetadata{
			Tools:     &CdxTools{Components: []CdxComponent{{Type: "application", Author: "anchore", Name: doc.Descriptor.Name, Version: doc.Descriptor.Version}}},
			Component: &CdxComponent{Type: "file", BOMRef: doc.Source.ID, Name: doc.Source.Name, Version: doc.Source.Version},
		},
	}

	packages := map[string]bool{}
	for _, a := range doc.Artifacts {
		packages[a.ID] = true
		c := CdxComponent{Type: "library", BOMRef: a.ID, Name: a.Name, Version: a.Version, PURL: a.PURL}
		for i, cpe := range a.CPEs {
			if i == 0 {
				c.CPE = cpe.CPE
			} else {
				c.Properties = append(c.Properties, CdxProperty{Name: "syft:cpe23", Value: cpe.CPE})
			}
		}
		for _, l := range a.Licenses {
			entry := CdxLicenseEntry{}
			switch expression := strings.TrimSpace(l.SPDXExpression); {
			case expression != "" && !strings.ContainsAny(expression, " ()"):
				entry.License = &CdxLicense{ID: expression}
			case expression != "":
				entry.Expression = expression
			case strings.TrimSpace(l.Value) != "":
				entry.License = &CdxLicense{Name: strings.TrimSpace(l.Value)}
			default:
				continue
			}
			if entry.License != nil && len(l.URLs) > 0 {
				entry.License.URL = l.URLs[0]
			}
			c.Licenses = append(c.Licenses, entry)
		}
		var java syftJavaArchive
		if decodeMetadata(a.MetadataType, a.Metadata, "java-archive", &java) {
			c.Hashes = cdxHashes(java.Digest)
			if pom := java.PomProject; pom != nil {
				c.Description = pom.Description
				if pom.URL != "" {
					c.ExternalReferences = append(c.ExternalReferences, CdxExternalReference{Type: "website", URL: pom.URL})
				}
			}
		}

		c.Properties = append(c.Properties, CdxProperty{Name: "syft:package:foundBy", Value: a.FoundBy})
		if a.Language != "" {
			c.Properties = append(c.Properties, CdxProperty{Name: "syft:package:language", Value: a.Language})
		}
		c.Properties = append(c.Properties, CdxProperty{Name: "syft:package:type", Value: a.Type})
		if a.MetadataType != "" {
			c.Properties = append(c.Properties, CdxProperty{Name: "syft:package:metadataType", Value: a.MetadataType})
		}
		for i, location := range a.Locations {
			c.Properties = append(c.Properties, CdxProperty{Name: "syft:location:" + strconv.Itoa(i) + ":path", Value: location.Path})
		}
		if java.VirtualPath != "" {
			c.Properties = append(c.Properties, CdxProperty{Name: "syft:metadata:virtualPath", Value: java.VirtualPath})
		}
		bom.Components = append(bom.Components, c)
	}

	for _, f := range doc.Files {
		if len(f.Digests) == 0 {
			continue
		}
		bom.Components = append(bom.Components, CdxComponent{
			Type:   "file",
			BOMRef: f.ID,
			Name:   strings.TrimPrefix(f.Location.Path, "/"), // relative to the scanned source
			Hashes: cdxHashes(f.Digests),
		})
	}

	dependencies := map[string]*CdxDependency{}
	var order []string
	for _, r := range doc.ArtifactRelationships {
		// `dependency-of`: the parent is a dependency of the child
		if r.Type != "dependency-of" || !packages[r.Parent] || !packages[r.Child] {
			continue
		}
		dep, ok := dependencies[r.Child]
		if !ok {
			dep = &CdxDependency{Ref: r.Child}
			dependencies[r.Child] = dep
			order = append(order, r.Child)
		}
		if !slices.Contains(dep.DependsOn, r.Parent) {
			dep.DependsOn = append(dep.DependsOn, r.Parent)
		}
	}
	for _, ref := range order {
		bom.Dependencies = append(bom.Dependencies, *dependencies[ref])
	}

	return bom, nil
}

// cdxHashes converts syft digests (`sha1`, `sha256`, ...) to CycloneDX hashes (`SHA-1`, `SHA-256`, ...).
func cdxHashes(digests []syftDigest) []CdxHash {
	var hashes []CdxHash
	for _, d := range digests {
		alg := strings.ToUpper(d.Algorithm)
		if strings.HasPrefix(alg, "SHA") && !strings.HasPrefix(alg, "SHA-") && !strings.HasPrefix(alg, "SHA3") {
			alg = "SHA-" + strings.TrimPrefix(alg, "SHA") // sha1 -> SHA-1, sha256 -> SHA-256
		}
		if alg != "" && d.Value != "" {
			hashes = append(hashes, CdxHash{Alg: alg, Content: d.Value})
		}
	}
	return hashes
}

// SyftPinnedCommits returns the commits GitHub Actions / reusable workflows are pinned to, by package identity key
// (NormalizePURL): syft's `github-actions-use-statement` metadata keeps the full `uses` value (`actions/checkout@<sha>`
// for `uses: actions/checkout@<sha> # v4.2.2`), while its purl only has the version from the comment. Packages that
// aren't pinned to a commit are left out.
func SyftPinnedCommits(content []byte) (map[string][]string, error) {
	doc, err := parseSyftJSON(content)
	if err != nil {
		return nil, err
	}

	commits := map[string][]string{}
	for _, artifact := range doc.Artifacts {
		var use syftGithubActionsUse
		if !decodeMetadata(artifact.MetadataType, artifact.Metadata, "github-actions-use-statement", &use) {
			continue
		}
		key, ok := NormalizePURL(artifact.PURL)
		match := pinnedRef.FindStringSubmatch(strings.TrimSpace(use.Value))
		if !ok || match == nil {
			continue
		}
		commit := strings.ToLower(match[1])
		if !slices.Contains(commits[key], commit) {
			commits[key] = append(commits[key], commit)
		}
	}
	return commits, nil
}
