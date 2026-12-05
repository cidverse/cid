package sbommerge

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/syft/syftsbom"
	"github.com/cidverse/cid/pkg/constants"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/sbom"
)

const URI = "builtin://actions/sbom-merge"

// DistributionArtifactQuery selects the release files that are the SBOM's subjects, of every module: the release names
// (common.ReleaseFileNames) depend on all of them.
const DistributionArtifactQuery = `(artifact_type == "binary" || artifact_type == "` + common.ArtifactTypeMavenBundle + `")`

// now is the creation time fallback if the commit time is unknown, replaced in tests.
var now = time.Now

type Action struct {
	Sdk actionsdk.SDKClient
}

type Config struct {
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name:        "sbom-merge",
		Description: `Merges all CycloneDX SBOMs of the module (syft, build plugins) into one cid SBOM: SPDX 3 as master document with per-tool provenance, plus a CycloneDX 1.6 export.`,
		Category:    "sbom",
		Scope:       actionsdk.ActionScopeModule,
		Rules: []actionsdk.ActionRule{
			{
				Type:       "cel",
				Expression: `MODULE_BUILD_SYSTEM in ` + syftsbom.BuildSystemsCELList(),
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: []actionsdk.ActionAccessEnv{
				{
					Name:        "CID_SBOM_SUPPLIER",
					Description: "Supplier of the module in the cid SBOM (organization name), defaults to the project (path and repository url).",
				},
			},
			Executables: []actionsdk.ActionAccessExecutable{},
			Network:     []actionsdk.ActionAccessNetwork{},
		},
		Input: actionsdk.ActionInput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   common.SBOMArtifactType,
					Format: common.SBOMFormatCycloneDX,
				},
				{
					Type:   common.SBOMArtifactType,
					Format: common.SBOMFormatSyftJSON,
				},
				// the released files are the SBOM's subjects (hasDistributionArtifact)
				{
					Type: "binary",
				},
				{
					Type:   common.ArtifactTypeMavenBundle,
					Format: common.ArtifactFormatZip,
				},
			},
		},
		Output: actionsdk.ActionOutput{
			Artifacts: common.SBOMOutputArtifacts,
		},
	}
}

func (a Action) GetConfig(d *actionsdk.ModuleExecutionContextV1Response) (Config, error) {
	cfg := Config{}

	if err := common.ParseAndValidateConfig(d.Config.Config, d.Env, &cfg); err != nil {
		return cfg, err
	}

	return cfg, nil
}

func (a Action) Execute() (err error) {
	// query action data
	d, err := a.Sdk.ModuleExecutionContextV1()
	if err != nil {
		return err
	}

	// parse config
	_, err = a.GetConfig(d)
	if err != nil {
		return err
	}

	artifacts, err := a.Sdk.ArtifactListV1(actionsdk.ArtifactListRequest{Query: fmt.Sprintf(`artifact_type == %q && module == %q`, common.SBOMArtifactType, d.Module.Slug)})
	if err != nil {
		return err
	}
	// inputs: the CycloneDX SBOMs of build plugins and syft's own format (syft-sbom)
	var inputs []sbom.Input
	for _, artifact := range artifacts {
		if strings.HasPrefix(artifact.Name, common.CIDSBOMPrefix) {
			continue
		}
		if artifact.Format != common.SBOMFormatCycloneDX && artifact.Format != common.SBOMFormatSyftJSON {
			_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "debug", Message: "skipping sbom of unsupported format", Context: map[string]interface{}{"artifact": artifact.ArtifactID, "format": artifact.Format}})
			continue
		}

		content, dlErr := a.Sdk.ArtifactDownloadByteArrayV1(actionsdk.ArtifactDownloadByteArrayRequest{ID: artifact.ArtifactID})
		if dlErr != nil {
			return fmt.Errorf("failed to retrieve sbom %s: %w", artifact.ArtifactID, dlErr)
		}
		digest := sha256.Sum256(content.Bytes)
		inputs = append(inputs, sbom.Input{
			Name:          artifact.Name,
			SHA256:        hex.EncodeToString(digest[:]),
			Format:        artifact.Format,
			FormatVersion: artifact.FormatVersion,
			Content:       content.Bytes,
		})
	}
	if len(inputs) == 0 {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "no sbom found for module, skipping merge", Context: map[string]interface{}{"module": d.Module.Slug}})
		return nil
	}

	// merge
	version := ""
	if d.Env["NCI_COMMIT_REF_TYPE"] == "tag" {
		version = d.Env["NCI_COMMIT_REF_RELEASE"]
	}
	// subjects first: the published coordinates of a maven bundle are the module's purl
	subjects, poms, err := a.distributionArtifacts(d)
	if err != nil {
		return err
	}
	rootPURL, rootPOM := publishedPURL(subjects)
	published := parsePOM(poms[rootPOM])
	supplier, supplierType, supplierURL := rootSupplier(d.Env)
	doc, err := sbom.MergeCycloneDX(sbom.MergeOptions{
		Name:                d.Module.Name,
		Version:             version,
		RootPURL:            rootPURL,
		RootHashes:          primaryArtifactHashes(subjects, rootPOM),
		RootLicenses:        published.licenses(),
		RootSupplier:        supplier,
		RootSupplierType:    supplierType,
		RootSupplierURL:     supplierURL,
		RootCopyright:       a.copyright(d.Module.ModuleDir),
		RuntimeDependencies: published.runtimeDependencies(),
		BaseDir:             d.Module.ModuleDir,
		BuildTools:          buildTools(d.InputTools, constants.Version, constants.BinaryHash),
	}, inputs)
	if err != nil {
		// contradicting inputs (different hashes / repositories for one package) fail the release: a different
		// artifact than the build resolved, tampering or dependency confusion
		var conflictErr *sbom.ConflictError
		if errors.As(err, &conflictErr) {
			for _, c := range conflictErr.Conflicts {
				_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "error", Message: "sbom conflict", Context: map[string]interface{}{"package": c.Package, "kind": c.Kind, "values": c.Values}})
			}
		}
		return fmt.Errorf("failed to merge sboms: %w", err)
	}
	logSummary(a.Sdk, doc)
	doc.Artifacts = subjects

	opts := sbom.WriteOptions{
		Namespace:   namespace(d, version),
		Created:     a.creationTime(d),
		ToolVersion: constants.Version,
	}

	// store: SPDX 3 master document and CycloneDX export
	spdx, err := sbom.WriteSPDX3(doc, opts)
	if err != nil {
		return fmt.Errorf("failed to write spdx 3 sbom: %w", err)
	}
	cdx, err := sbom.WriteCycloneDX(doc, opts)
	if err != nil {
		return fmt.Errorf("failed to write cyclonedx sbom: %w", err)
	}
	outputs := []actionsdk.ArtifactUploadRequest{
		{
			File:          common.CIDSBOMPrefix + d.Module.Slug + ".spdx3.json",
			ContentBytes:  spdx,
			Module:        d.Module.Slug,
			Type:          common.SBOMArtifactType,
			Format:        common.SBOMFormatSPDX,
			FormatVersion: sbom.SPDX3Version,
		},
		{
			File:          common.CIDSBOMPrefix + d.Module.Slug + ".cdx.json",
			ContentBytes:  cdx,
			Module:        d.Module.Slug,
			Type:          common.SBOMArtifactType,
			Format:        common.SBOMFormatCycloneDX,
			FormatVersion: sbom.CycloneDXVersion,
		},
	}
	for _, output := range outputs {
		if _, _, err = a.Sdk.ArtifactUploadV1(output); err != nil {
			return fmt.Errorf("failed to store %s: %w", output.File, err)
		}
	}

	return nil
}

// distributionArtifacts returns the module's released files, named and hashed like the subjects of the release
// attestation (sigstore-sign): binaries and maven bundles by their release asset name, the files of a maven bundle by
// their repository path. The release names are derived from the binaries / bundles of every module, so collision
// prefixes (`<module>_<name>`) match the release. The poms in the bundles are returned by repository path.
func (a Action) distributionArtifacts(d *actionsdk.ModuleExecutionContextV1Response) ([]sbom.DistributionArtifact, map[string][]byte, error) {
	all, err := a.Sdk.ArtifactListV1(actionsdk.ArtifactListRequest{Query: DistributionArtifactQuery})
	if err != nil {
		return nil, nil, err
	}
	poms := map[string][]byte{}
	names := common.ReleaseFileNames(all)

	var result []sbom.DistributionArtifact
	for _, artifact := range all {
		if artifact.Module != d.Module.Slug {
			continue
		}
		name := names[artifact.ArtifactID]

		digest := artifact.SHA256
		var content []byte
		if digest == "" || artifact.Type == common.ArtifactTypeMavenBundle {
			dl, dlErr := a.Sdk.ArtifactDownloadByteArrayV1(actionsdk.ArtifactDownloadByteArrayRequest{ID: artifact.ArtifactID})
			if dlErr != nil {
				return nil, nil, fmt.Errorf("failed to retrieve artifact %s: %w", artifact.ArtifactID, dlErr)
			}
			content = dl.Bytes
			if digest == "" {
				sum := sha256.Sum256(content)
				digest = hex.EncodeToString(sum[:])
			}
		}
		result = append(result, sbom.DistributionArtifact{Name: name, SHA256: digest, Type: artifact.Type, Format: artifact.Format})

		if artifact.Type == common.ArtifactTypeMavenBundle {
			entries, entryErr := common.MavenBundleEntries(content)
			if entryErr != nil {
				return nil, nil, fmt.Errorf("failed to read maven bundle %s: %w", artifact.ArtifactID, entryErr)
			}
			for _, entry := range entries {
				result = append(result, sbom.DistributionArtifact{Name: entry.Path, SHA256: entry.SHA256, Bundle: name})
			}
			for path, pom := range bundlePOMs(content) {
				poms[path] = pom
			}
		}
	}

	sort.SliceStable(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, poms, nil
}

// bundlePOMs returns the poms in a maven bundle by repository path, unreadable entries are skipped (the bundle was
// verified by MavenBundleEntries already).
func bundlePOMs(content []byte) map[string][]byte {
	poms := map[string][]byte{}
	reader, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return poms
	}
	for _, f := range reader.File {
		if f.FileInfo().IsDir() || !strings.HasSuffix(f.Name, ".pom") {
			continue
		}
		rc, openErr := f.Open()
		if openErr != nil {
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(rc, 4<<20))
		_ = rc.Close()
		if readErr == nil {
			poms[strings.TrimPrefix(f.Name, "/")] = data
		}
	}
	return poms
}

// pom is the part of a published pom the cid SBOM uses.
type pom struct {
	Licenses []struct {
		Name string `xml:"name"`
		URL  string `xml:"url"`
	} `xml:"licenses>license"`
	Dependencies []struct {
		GroupID    string `xml:"groupId"`
		ArtifactID string `xml:"artifactId"`
		Scope      string `xml:"scope"`
	} `xml:"dependencies>dependency"`
}

// parsePOM parses a pom, nil if it is empty or invalid.
func parsePOM(content []byte) *pom {
	if len(content) == 0 {
		return nil
	}
	var p pom
	if err := xml.Unmarshal(content, &p); err != nil {
		return nil
	}
	return &p
}

// licenses returns the licenses the pom declares (`<licenses><license><name>/<url>`), as free-text names: a pom
// license name is no verified SPDX id.
func (p *pom) licenses() []sbom.License {
	if p == nil {
		return nil
	}
	var licenses []sbom.License
	for _, l := range p.Licenses {
		name, licenseURL := strings.TrimSpace(l.Name), strings.TrimSpace(l.URL)
		if name == "" {
			name = licenseURL
		}
		if name == "" {
			continue
		}
		licenses = append(licenses, sbom.License{Kind: "name", Value: name, URL: licenseURL, Comment: "declared in the published pom"})
	}
	return licenses
}

// rootSupplier returns who supplies the module: CID_SBOM_SUPPLIER (an organization), else the project itself
// (NCI_PROJECT_PATH, an Agent: account / group / organization unknown) with its url (NCI_REPOSITORY_URL).
func rootSupplier(env map[string]string) (name string, agentType string, supplierURL string) {
	if configured := strings.TrimSpace(env["CID_SBOM_SUPPLIER"]); configured != "" {
		return configured, sbom.SupplierOrganization, ""
	}
	project := strings.Trim(strings.TrimSpace(env["NCI_PROJECT_PATH"]), "/")
	if project == "" {
		return "", "", ""
	}
	return project, sbom.SupplierAgent, strings.TrimSpace(env["NCI_REPOSITORY_URL"])
}

// runtimeDependencies returns the pom's runtime dependencies (scope compile / runtime / none) as version-less maven
// purls; nil without pom (unknown), empty if it has none.
func (p *pom) runtimeDependencies() []string {
	if p == nil {
		return nil
	}
	dependencies := []string{}
	for _, dep := range p.Dependencies {
		scope := strings.TrimSpace(dep.Scope)
		group, artifact := strings.TrimSpace(dep.GroupID), strings.TrimSpace(dep.ArtifactID)
		if (scope != "" && scope != "compile" && scope != "runtime") || group == "" || artifact == "" {
			continue
		}
		dependencies = append(dependencies, "pkg:maven/"+group+"/"+artifact)
	}
	return dependencies
}

// licenseFiles are the license files checked in the module directory for copyright statements.
var licenseFiles = []string{"LICENSE", "LICENSE.md", "LICENSE.txt", "LICENCE", "LICENCE.md", "COPYING", "COPYING.md"}

// copyrightLine matches a copyright statement with a year (`Copyright (c) 2025 Name`, `© 2024-2026 Name`), skipping
// license text that merely mentions copyright and templates (`Copyright [yyyy] [name of copyright owner]`).
var copyrightLine = regexp.MustCompile(`(?i)^\s*(copyright\b|©|\(c\)).*\b(19|20)\d{2}\b`)

// copyright returns the copyright statements of the module's license file, one per line, empty if there are none.
func (a Action) copyright(moduleDir string) string {
	for _, name := range licenseFiles {
		file := actionsdk.JoinPath(moduleDir, name)
		if !a.Sdk.FileExistsV1(file) {
			continue
		}
		content, err := a.Sdk.FileReadV1(file)
		if err != nil {
			continue
		}
		var statements []string
		for _, line := range strings.Split(content, "\n") {
			line = strings.TrimSpace(line)
			if copyrightLine.MatchString(line) && !slices.Contains(statements, line) {
				statements = append(statements, line)
			}
		}
		return strings.Join(statements, "\n")
	}
	return ""
}

// primaryArtifactHashes returns the hash of the module's primary published file, the package the root describes: the
// jar of the maven publication next to its pom (`<artifactId>-<version>.jar`), else the module's only binary. Nil if
// there is none (e.g. several binaries of a Go module: none of them is the module).
func primaryArtifactHashes(artifacts []sbom.DistributionArtifact, pomPath string) []sbom.Hash {
	if pomPath != "" {
		jar := strings.TrimSuffix(pomPath, ".pom") + ".jar"
		for _, artifact := range artifacts {
			if artifact.Name == jar && artifact.SHA256 != "" {
				return []sbom.Hash{{Alg: "SHA-256", Value: artifact.SHA256}}
			}
		}
	}
	var binaries []sbom.DistributionArtifact
	for _, artifact := range artifacts {
		if artifact.Bundle == "" && artifact.Type == "binary" {
			binaries = append(binaries, artifact)
		}
	}
	if len(binaries) == 1 && binaries[0].SHA256 != "" {
		return []sbom.Hash{{Alg: "SHA-256", Value: binaries[0].SHA256}}
	}
	return nil
}

// publishedPURL returns the maven purl the module is published under and the repository path of its pom, derived from
// the pom of its maven bundle (`<group path>/<artifactId>/<version>/<artifactId>-<version>.pom`), empty if there is none
// or several (a bundle of several artifacts: no single coordinate is the module's).
func publishedPURL(artifacts []sbom.DistributionArtifact) (string, string) {
	purl, pom := "", ""
	for _, artifact := range artifacts {
		if artifact.Bundle == "" || !strings.HasSuffix(artifact.Name, ".pom") {
			continue
		}
		parts := strings.Split(artifact.Name, "/")
		if len(parts) < 4 {
			continue
		}
		version, artifactID := parts[len(parts)-2], parts[len(parts)-3]
		if parts[len(parts)-1] != artifactID+"-"+version+".pom" {
			continue // e.g. timestamped snapshot file names
		}
		candidate := "pkg:maven/" + strings.Join(parts[:len(parts)-3], ".") + "/" + artifactID + "@" + version
		if purl != "" && purl != candidate {
			return "", ""
		}
		purl, pom = candidate, artifact.Name
	}
	return purl, pom
}

// creationTime returns the commit time (NCI_COMMIT_TIMESTAMP, RFC 3339), so the cid SBOM of a commit is reproducible
// byte for byte. Falls back to the current time (with a warning) if the variable is missing or invalid.
func (a Action) creationTime(d *actionsdk.ModuleExecutionContextV1Response) time.Time {
	value := d.Env["NCI_COMMIT_TIMESTAMP"]
	if value != "" {
		if t, err := time.Parse(time.RFC3339, value); err == nil {
			return t.UTC()
		}
	}
	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: "commit timestamp missing or invalid, sbom creation time is the current time", Context: map[string]interface{}{"NCI_COMMIT_TIMESTAMP": value}})
	return now().UTC()
}

// namespace returns the SPDX element id prefix: unique per project, module and version (commit for non-releases).
func namespace(d *actionsdk.ModuleExecutionContextV1Response, version string) string {
	parts := []string{"urn", "cid", "sbom"}
	if project := d.Env["NCI_PROJECT_PATH"]; project != "" {
		parts = append(parts, url.PathEscape(project))
	}
	parts = append(parts, url.PathEscape(d.Module.Slug))
	if version != "" {
		parts = append(parts, url.PathEscape(version))
	} else if commit := d.Env["NCI_COMMIT_HASH"]; commit != "" {
		parts = append(parts, url.PathEscape(commit))
	}
	return strings.Join(parts, ":") + ":"
}

// logSummary logs how many packages each input contributed and how many only one tool found, the coverage gaps the
// merge closes.
func logSummary(sdk actionsdk.SDKClient, doc *sbom.Document) {
	onlyIn := map[string]int{}
	shared := 0
	for _, pkg := range doc.Packages {
		if pkg.Key == sbom.RootKey {
			continue
		}
		tools := doc.InputTools(pkg.SourceInputs())
		if len(tools) > 1 {
			shared++
			continue
		}
		for _, t := range tools {
			onlyIn[doc.Tool(t).Label()]++
		}
	}

	inputs := map[string]int{}
	for _, in := range doc.Inputs {
		inputs[in.Name] = in.Components
	}
	_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "merged sboms", Context: map[string]interface{}{
		"inputs":         inputs,
		"packages":       len(doc.Packages) - 1,
		"multiple_tools": shared,
		"single_tool":    onlyIn,
	}})
}
