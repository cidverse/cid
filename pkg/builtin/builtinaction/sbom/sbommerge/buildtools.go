package sbommerge

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/sbom"
)

// buildTools returns the tools that built the module's release inputs: cid itself (it ran every step and the merge)
// and every container action / executable that ran in the steps this step consumes the output of (their audit log).
// The same tool in several steps is one entry, its comment lists the steps.
func buildTools(inputTools []actionsdk.ExecutedTool, cidVersion string, cidHash string) []sbom.BuildTool {
	// cid: ran every step (builtin actions leave no audit entry of their own) and this merge
	cid := sbom.BuildTool{Name: "cid", Version: cidVersion, Supplier: "cidverse", SupplierType: sbom.SupplierAgent, SupplierURL: "https://github.com/cidverse",
		Comment: "ran every cid step (builtin actions are part of cid)"}
	if cidVersion != "" {
		cid.PURL = "pkg:github/cidverse/cid@v" + strings.TrimPrefix(cidVersion, "v")
	}
	if cidHash != "" {
		cid.Hashes = []sbom.Hash{{Alg: "SHA-256", Value: cidHash}}
	}
	tools := []sbom.BuildTool{cid}

	type entry struct {
		tool      sbom.BuildTool
		steps     []string
		locations []string
	}
	var entries []*entry
	index := map[string]*entry{}
	for _, t := range inputTools {
		tool := sbom.BuildTool{Name: t.Name, Version: t.Version}
		id := t.Type + "|" + t.Name + "|" + t.Version + "|" + t.URI + "|" + t.Digest
		location := ""
		if algorithm, value, found := strings.Cut(t.Digest, ":"); found && algorithm == "sha256" && value != "" {
			// a host executable: identified by its content
			tool.Hashes = []sbom.Hash{{Alg: "SHA-256", Value: value}}
		}
		if image, ok := parseOCIImage(t.URI, t.Reference); ok {
			// a container image: identified by its digest, whatever action / executable name it was used under
			id = "oci|" + image.digest
			tool.Name = image.name()
			tool.Version = firstNonEmpty(t.Version, image.tag)
			tool.PURL = image.purl()
			if value, found := strings.CutPrefix(image.digest, "sha256:"); found {
				tool.Hashes = []sbom.Hash{{Alg: "SHA-256", Value: value}}
			}
			if i := strings.LastIndex(image.repository, "/"); i > 0 {
				tool.Supplier, tool.SupplierType = image.repository[:i], sbom.SupplierAgent
			}
		} else {
			// e.g. a nix store path / nix-shell package: kept as where the tool came from
			location = t.URI
		}

		e, ok := index[id]
		if !ok {
			e = &entry{tool: tool}
			index[id] = e
			entries = append(entries, e)
		}
		if t.Step != "" && !slices.Contains(e.steps, t.Step) {
			e.steps = append(e.steps, t.Step)
		}
		if location != "" && !slices.Contains(e.locations, location) {
			e.locations = append(e.locations, location)
		}
	}

	for _, e := range entries {
		if len(e.steps) > 0 {
			e.tool.Comment = "ran in cid step(s): " + strings.Join(e.steps, ", ")
			if len(e.locations) > 0 {
				e.tool.Comment += "; from " + strings.Join(e.locations, ", ")
			}
		}
		tools = append(tools, e.tool)
	}
	return tools
}

// ociImage is a digest-pinned container image reference.
type ociImage struct {
	repository string // e.g. `ghcr.io/cidverse/jdk`
	tag        string // optional
	digest     string // `<algorithm>:<hex>`
}

// parseOCIImage parses a digest-pinned image uri (`oci://<repository>[:<tag>]@<digest>`), with the tag from the uri or
// the human readable reference (`<repository>:<tag>`). ok is false for other uris (an executable on the host, the nix
// store) and images without digest.
func parseOCIImage(uri string, reference string) (ociImage, bool) {
	ref, found := strings.CutPrefix(uri, "oci://")
	if !found {
		return ociImage{}, false
	}
	i := strings.LastIndex(ref, "@")
	if i <= 0 || !strings.Contains(ref[i+1:], ":") {
		return ociImage{}, false
	}
	image := ociImage{digest: ref[i+1:]}
	image.repository, image.tag = splitTag(ref[:i])
	if image.tag == "" {
		if named, tag := splitTag(reference); named == image.repository {
			image.tag = tag
		}
	}
	return image, image.repository != ""
}

// name is the last path segment of the repository.
func (i ociImage) name() string {
	return i.repository[strings.LastIndex(i.repository, "/")+1:]
}

// purl returns the package url: purl spec type oci, the full repository goes into repository_url.
func (i ociImage) purl() string {
	purl := fmt.Sprintf("pkg:oci/%s@%s?repository_url=%s", strings.ToLower(i.name()), strings.ReplaceAll(i.digest, ":", "%3A"), i.repository)
	if i.tag != "" {
		purl += "&tag=" + i.tag
	}
	return purl
}

// splitTag splits `<repository>:<tag>` (a registry port, `host:5000/...`, is no tag).
func splitTag(image string) (repository string, tag string) {
	if i := strings.LastIndex(image, ":"); i > strings.LastIndex(image, "/") {
		return image[:i], image[i+1:]
	}
	return image, ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
