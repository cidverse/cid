package sbom

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	SPDX3Version = "3.0.1"
	SPDX3Context = "https://spdx.org/rdf/3.0.1/spdx-context.jsonld"

	// ExtensionNamespace is the IRI namespace of cid's SPDX 3 extension types and properties.
	ExtensionNamespace = "https://cidverse.github.io/cid/spdx/v1#"
	// ExtensionSourceEvidence is the extension type recording which input / tool reported an element and how.
	ExtensionSourceEvidence = ExtensionNamespace + "SourceEvidence"

	// MergeBuildType is the build_buildType of the merge, recorded as SPDX 3 Build element.
	MergeBuildType = "https://cidverse.github.io/cid/sbom-merge/v1"

	// NoAssertion is the copyright text of elements no input states a copyright for.
	NoAssertion = "NOASSERTION"
	// NoAssertionLicense is the SPDX 3 individual for "no assertion can be made about the license", the target of
	// hasDeclaredLicense for elements no input states a license for.
	NoAssertionLicense = "expandedlicensing_NoAssertionLicense"
)

var licenseRefSanitizer = regexp.MustCompile(`[^A-Za-z0-9.-]+`)

// WriteOptions configure the serialized documents.
type WriteOptions struct {
	// Namespace prefixes every SPDX element id, must be an IRI prefix, e.g. `urn:cid:sbom:app:1.0.0:`.
	Namespace string
	// Created is the creation timestamp of the document.
	Created time.Time
	// ToolVersion is the cid version recorded as merging tool.
	ToolVersion string
}

type node = map[string]any

type spdx3Writer struct {
	doc           *Document
	opts          WriteOptions
	graph         []node
	elements      []string
	creationInfos map[string]string
	licenses      map[string]string
	organizations map[string]string
	relationships int
	toolIDs       map[string]string
	inputIDs      []string
	cidToolID     string
	agentID       string
}

// WriteSPDX3 serializes the document as SPDX 3.0.1 JSON-LD. Provenance is expressed with standard SPDX 3 fields where
// they exist: every source tool is a Tool element, every element's CreationInfo lists the tools whose inputs reported
// it (createdUsing), licenses and dependencies are relationships with their own CreationInfo, and the inputs are
// recorded as `hasInput` of a Build element. Detection evidence per input goes into the ExtensionSourceEvidence
// extension, CycloneDX properties into the standard extension_CdxPropertiesExtension.
func WriteSPDX3(doc *Document, opts WriteOptions) ([]byte, error) {
	if opts.Namespace == "" {
		return nil, fmt.Errorf("spdx namespace is required")
	}
	w := &spdx3Writer{
		doc:           doc,
		opts:          opts,
		creationInfos: map[string]string{},
		licenses:      map[string]string{},
		organizations: map[string]string{},
		toolIDs:       map[string]string{},
	}
	w.write()

	return json.MarshalIndent(node{
		"@context": SPDX3Context,
		"@graph":   w.graph,
	}, "", "  ")
}

func (w *spdx3Writer) id(kind string, name string) string {
	return w.opts.Namespace + kind + "/" + url.PathEscape(name)
}

func (w *spdx3Writer) add(n node, listed bool) {
	w.graph = append(w.graph, n)
	if id, ok := n["spdxId"].(string); ok && listed {
		w.elements = append(w.elements, id)
	}
}

// creationInfo returns the blank node id of the CreationInfo for elements created from the given tools (plus cid).
func (w *spdx3Writer) creationInfo(toolIDs []string) string {
	using := slices.Clone(toolIDs)
	if !slices.Contains(using, w.cidToolID) {
		using = append(using, w.cidToolID)
	}
	signature := strings.Join(using, " ")
	if id, ok := w.creationInfos[signature]; ok {
		return id
	}

	id := fmt.Sprintf("_:creationinfo-%d", len(w.creationInfos))
	w.creationInfos[signature] = id
	w.graph = append(w.graph, node{
		"type":         "CreationInfo",
		"@id":          id,
		"specVersion":  SPDX3Version,
		"created":      w.opts.Created.UTC().Format(time.RFC3339),
		"createdBy":    []string{w.agentID},
		"createdUsing": using,
	})
	return id
}

func (w *spdx3Writer) inputsCreationInfo(inputs []int) string {
	var tools []string
	for _, t := range w.doc.InputTools(inputs) {
		tools = append(tools, w.toolIDs[t])
	}
	return w.creationInfo(tools)
}

func (w *spdx3Writer) relationship(from string, to []string, typ string, creationInfo string) node {
	w.relationships++
	n := node{
		"type":             "Relationship",
		"spdxId":           w.id("relationship", fmt.Sprintf("%d", w.relationships)),
		"creationInfo":     creationInfo,
		"from":             from,
		"to":               to,
		"relationshipType": typ,
	}
	w.add(n, true)
	return n
}

// licenseID returns the id of the LicenseExpression element for a license, created on first use. A license reference
// (LicenseRef-*) with a url maps to it via simplelicensing_customIdToUri.
func (w *spdx3Writer) licenseID(license *License, creationInfo string) string {
	expression := spdxLicenseExpression(license)
	if id, ok := w.licenses[expression]; ok {
		return id
	}
	id := w.id("license", expression)
	w.licenses[expression] = id
	n := node{
		"type":                              "simplelicensing_LicenseExpression",
		"spdxId":                            id,
		"creationInfo":                      creationInfo,
		"simplelicensing_licenseExpression": expression,
	}
	if license.Kind == "name" && license.URL != "" {
		n["simplelicensing_customIdToUri"] = []node{{"type": "DictionaryEntry", "key": expression, "value": license.URL}}
	}
	w.add(n, true)
	return id
}

// supplier returns the id of the agent element (Organization, Person or Agent) for a supplier, created on first use;
// a supplier url becomes its altWebPage reference.
func (w *spdx3Writer) supplier(name string, agentType string, url string, creationInfo string) string {
	agentType = firstNonEmpty(agentType, SupplierOrganization)
	if id, ok := w.organizations[agentType+"\x00"+name]; ok {
		return id
	}
	kind := map[string]string{SupplierOrganization: "organization", SupplierPerson: "person", SupplierAgent: "supplier"}[agentType]
	id := w.id(firstNonEmpty(kind, "supplier"), name)
	w.organizations[agentType+"\x00"+name] = id
	n := node{
		"type":         agentType,
		"spdxId":       id,
		"creationInfo": creationInfo,
		"name":         name,
	}
	if url != "" {
		n["externalRef"] = []node{{"type": "ExternalRef", "externalRefType": "altWebPage", "locator": []string{url}}}
	}
	w.add(n, true)
	return id
}

func (w *spdx3Writer) write() {
	w.agentID = w.id("agent", "cid")
	w.cidToolID = w.id("tool", "cid")
	base := w.creationInfo(nil)

	w.add(node{
		"type":         "SoftwareAgent",
		"spdxId":       w.agentID,
		"creationInfo": base,
		"name":         "cid",
	}, true)
	w.add(node{
		"type":         "Tool",
		"spdxId":       w.cidToolID,
		"creationInfo": base,
		"name":         strings.TrimSpace("cid " + w.opts.ToolVersion),
	}, true)
	for _, tool := range w.doc.Tools {
		id := w.id("tool", tool.ID)
		w.toolIDs[tool.ID] = id
		n := node{
			"type":         "Tool",
			"spdxId":       id,
			"creationInfo": base,
			"name":         tool.Label(),
		}
		if tool.Vendor != "" {
			n["description"] = "vendor: " + tool.Vendor
		}
		w.add(n, true)
	}

	// inputs: one software_File per input document, created by the input's tools
	for i, in := range w.doc.Inputs {
		id := w.id("input", in.Name)
		w.inputIDs = append(w.inputIDs, id)
		n := node{
			"type":                    "software_File",
			"spdxId":                  id,
			"creationInfo":            w.inputsCreationInfo([]int{i}),
			"name":                    in.Name,
			"software_primaryPurpose": "bom",
			"software_contentType":    contentType(in.Format),
			"software_copyrightText":  NoAssertion,
		}
		if in.SHA256 != "" {
			n["verifiedUsing"] = []node{{"type": "Hash", "algorithm": "sha256", "hashValue": in.SHA256}}
		}
		w.add(n, true)
	}

	// packages
	for _, pkg := range w.doc.Packages {
		w.add(w.packageNode(pkg, base), true)
	}

	// licenses: one hasDeclaredLicense / hasConcludedLicense relationship per package and license, created by the tools
	// of the inputs that stated it; a package without declared license gets an explicit NOASSERTION
	for _, pkg := range w.doc.Packages {
		for _, license := range pkg.Licenses {
			relationshipType := "hasDeclaredLicense"
			if license.Concluded {
				relationshipType = "hasConcludedLicense"
			}
			r := w.relationship(w.packageID(pkg.Key), []string{w.licenseID(license, base)}, relationshipType, w.inputsCreationInfo(license.Inputs))
			if license.Comment != "" {
				r["comment"] = license.Comment
			}
		}
		if len(pkg.DeclaredLicenses()) == 0 {
			w.relationship(w.packageID(pkg.Key), []string{NoAssertionLicense}, "hasDeclaredLicense", base)
		}
	}
	for _, id := range w.inputIDs {
		w.relationship(id, []string{NoAssertionLicense}, "hasDeclaredLicense", base)
	}

	// subjects: the released files, distribution artifacts of the root with its declared licenses (they are the module);
	// a maven bundle contains its files
	var artifactIDs []string
	bundleIDs := map[string]string{}
	bundleFiles := map[string][]string{}
	rootPackage := w.doc.Package(RootKey)
	rootLicenses := rootPackage.DeclaredLicenses()
	for _, artifact := range w.doc.Artifacts {
		id := w.id("artifact", artifact.Name)
		artifactIDs = append(artifactIDs, id)
		if artifact.Type == ArtifactTypeMavenBundle {
			bundleIDs[artifact.Name] = id
		}
		if artifact.Bundle != "" {
			bundleFiles[artifact.Bundle] = append(bundleFiles[artifact.Bundle], id)
		}
		n := node{
			"type":                    "software_File",
			"spdxId":                  id,
			"creationInfo":            base,
			"name":                    artifact.Name,
			"software_primaryPurpose": artifactPurpose(artifact),
			"software_copyrightText":  firstNonEmpty(rootPackage.Copyright, NoAssertion),
		}
		if rootPackage.Supplier != "" {
			n["suppliedBy"] = w.supplier(rootPackage.Supplier, rootPackage.SupplierType, rootPackage.SupplierURL, base)
		}
		if artifact.SHA256 != "" {
			n["verifiedUsing"] = []node{{"type": "Hash", "algorithm": "sha256", "hashValue": artifact.SHA256}}
		}
		w.add(n, true)

		for _, license := range rootLicenses {
			r := w.relationship(id, []string{w.licenseID(license, base)}, "hasDeclaredLicense", base)
			r["comment"] = "declared license of the released module"
		}
		if len(rootLicenses) == 0 {
			w.relationship(id, []string{NoAssertionLicense}, "hasDeclaredLicense", base)
		}
	}
	if len(artifactIDs) > 0 {
		w.relationship(w.packageID(RootKey), artifactIDs, "hasDistributionArtifact", base)
	}
	for _, artifact := range w.doc.Artifacts {
		if files := bundleFiles[artifact.Name]; artifact.Type == ArtifactTypeMavenBundle && len(files) > 0 {
			w.relationship(bundleIDs[artifact.Name], files, "contains", base)
		}
	}

	// edges, grouped by source package, type and reporting inputs
	type group struct {
		from, typ, scope string
		inputs           []int
		inferred         bool
		to               []string
	}
	var groups []*group
	index := map[string]*group{}
	for _, edge := range w.doc.Edges {
		inputs := slices.Clone(edge.Inputs)
		slices.Sort(inputs)
		key := fmt.Sprintf("%s\x00%s\x00%v\x00%t\x00%s", edge.From, edge.Type, inputs, edge.Inferred, edge.Scope)
		g, ok := index[key]
		if !ok {
			g = &group{from: edge.From, typ: edge.Type, scope: edge.Scope, inputs: inputs, inferred: edge.Inferred}
			index[key] = g
			groups = append(groups, g)
		}
		g.to = append(g.to, w.packageID(edge.To))
	}
	for _, g := range groups {
		r := w.relationship(w.packageID(g.from), g.to, g.typ, w.inputsCreationInfo(g.inputs))
		if g.scope != "" {
			// e.g. build-time tooling / compileOnly dependencies: only part of the build, not of what the module ships
			r["type"] = "LifecycleScopedRelationship"
			r["scope"] = g.scope
		}
		if g.inferred {
			// no input reported a relationship for these packages, cid only knows they were found in the module
			r["completeness"] = "noAssertion"
			r["comment"] = "inferred by cid: found in the module, but no input reported a relationship to it"
		}
	}

	// the merge itself: a Build element with the input documents as inputs and the sbom as output
	sbomID := w.id("sbom", "cid")
	buildID := w.id("build", "sbom-merge")
	w.add(node{
		"type":            "build_Build",
		"spdxId":          buildID,
		"creationInfo":    base,
		"build_buildType": MergeBuildType,
	}, true)
	if len(w.inputIDs) > 0 {
		w.relationship(buildID, w.inputIDs, "hasInput", base)
	}
	w.relationship(buildID, []string{sbomID}, "hasOutput", base)

	sbomTypes := []string{}
	for _, in := range w.doc.Inputs {
		typ := "build"
		if in.Scanner {
			typ = "analyzed"
		}
		if !slices.Contains(sbomTypes, typ) {
			sbomTypes = append(sbomTypes, typ)
		}
	}
	slices.Sort(sbomTypes)

	elements := slices.Clone(w.elements)
	sbom := node{
		"type":         "software_Sbom",
		"spdxId":       sbomID,
		"creationInfo": base,
		"name":         strings.TrimSpace(w.doc.Name + " cid sbom"),
		"rootElement":  []string{w.packageID(RootKey)},
		"element":      elements,
	}
	if len(sbomTypes) > 0 {
		sbom["software_sbomType"] = sbomTypes
	}
	w.add(sbom, false)
	w.add(node{
		"type":               "SpdxDocument",
		"spdxId":             w.id("document", "cid"),
		"creationInfo":       base,
		"name":               strings.TrimSpace(w.doc.Name + " cid sbom"),
		"profileConformance": []string{"core", "software", "simpleLicensing", "expandedLicensing", "build", "extension"},
		"rootElement":        []string{sbomID},
		"element":            slices.Concat(elements, []string{sbomID}),
	}, false)
}

func (w *spdx3Writer) packageID(key string) string {
	if key == RootKey {
		return w.id("package", "root")
	}
	if pkg := w.doc.Package(key); pkg != nil && pkg.File {
		return w.id("file", strings.TrimPrefix(key, "file:"))
	}
	return w.id("package", key)
}

func (w *spdx3Writer) packageNode(pkg *Package, base string) node {
	creationInfo := base
	if len(pkg.Sources) > 0 {
		creationInfo = w.inputsCreationInfo(pkg.SourceInputs())
	}

	n := node{
		"type":         "software_Package",
		"spdxId":       w.packageID(pkg.Key),
		"creationInfo": creationInfo,
		"name":         firstNonEmpty(pkg.Name, pkg.Key),
	}
	if pkg.File {
		// a file (path relative to the module) syft found packages in: version, purl, home page and download location
		// are package properties
		n["type"] = "software_File"
		n["software_fileKind"] = "file"
	} else {
		if pkg.Version != "" {
			n["software_packageVersion"] = pkg.Version
		}
		if pkg.PURL != "" {
			n["software_packageUrl"] = pkg.PURL
		}
		if purpose := spdxPurpose(pkg.Type); purpose != "" {
			n["software_primaryPurpose"] = purpose
		}
	}
	if pkg.Description != "" {
		n["description"] = pkg.Description
	}
	if pkg.Comment != "" {
		n["comment"] = pkg.Comment
	}
	n["software_copyrightText"] = firstNonEmpty(pkg.Copyright, NoAssertion)
	if pkg.Supplier != "" {
		n["suppliedBy"] = w.supplier(pkg.Supplier, pkg.SupplierType, pkg.SupplierURL, base)
	}

	// external references: the first website / distribution url are the package's home page / download location, every
	// reference is an externalRef
	var externalRefs []node
	for _, ref := range pkg.ExternalRefs {
		if !pkg.File {
			if _, ok := n["software_homePage"]; !ok && ref.Type == "website" {
				n["software_homePage"] = ref.URL
			}
			if _, ok := n["software_downloadLocation"]; !ok && ref.Type == "distribution" {
				n["software_downloadLocation"] = ref.URL
			}
		}
		refType, comment := spdxExternalRefType(ref.Type)
		externalRef := node{"type": "ExternalRef", "externalRefType": refType, "locator": []string{ref.URL}}
		if comment != "" {
			externalRef["comment"] = comment
		}
		externalRefs = append(externalRefs, externalRef)
	}
	if len(externalRefs) > 0 {
		n["externalRef"] = externalRefs
	}

	var hashes []node
	for _, h := range pkg.Hashes {
		if alg := spdxHashAlgorithm(h.Alg); alg != "" {
			hash := node{"type": "Hash", "algorithm": alg, "hashValue": h.Value}
			if h.GitCommit {
				hash["comment"] = "git commit the package is pinned to"
			}
			hashes = append(hashes, hash)
		}
	}
	if len(hashes) > 0 {
		n["verifiedUsing"] = hashes
	}

	var identifiers []node
	for _, cpe := range pkg.CPEs {
		typ := "cpe23"
		if strings.HasPrefix(cpe, "cpe:/") {
			typ = "cpe22"
		}
		identifiers = append(identifiers, node{"type": "ExternalIdentifier", "externalIdentifierType": typ, "identifier": cpe})
	}
	// other purl spellings of the same package (e.g. with / without qualifiers), software_packageUrl is the preferred one
	for _, purl := range pkg.PURLs {
		if purl != pkg.PURL {
			identifiers = append(identifiers, node{"type": "ExternalIdentifier", "externalIdentifierType": "packageUrl", "identifier": purl})
		}
	}
	if len(identifiers) > 0 {
		n["externalIdentifier"] = identifiers
	}

	var extensions []node
	for _, s := range pkg.Sources {
		evidence := node{
			"type":                           ExtensionSourceEvidence,
			ExtensionNamespace + "input":     w.inputIDs[s.Input],
			ExtensionNamespace + "tool":      w.inputTools(s.Input),
			ExtensionNamespace + "technique": s.Technique,
		}
		if s.Confidence != nil {
			evidence[ExtensionNamespace+"confidence"] = *s.Confidence
		}
		if s.Value != "" {
			evidence[ExtensionNamespace+"detail"] = s.Value
		}
		if s.Scope != "" {
			evidence[ExtensionNamespace+"scope"] = s.Scope
		}
		extensions = append(extensions, evidence)
	}
	if len(pkg.Properties) > 0 {
		var entries []node
		for _, p := range pkg.Properties {
			entries = append(entries, node{"type": "extension_CdxPropertyEntry", "extension_cdxPropName": p.Name, "extension_cdxPropValue": p.Value})
		}
		extensions = append(extensions, node{"type": "extension_CdxPropertiesExtension", "extension_cdxProperty": entries})
	}
	if len(extensions) > 0 {
		n["extension"] = extensions
	}

	return n
}

func (w *spdx3Writer) inputTools(input int) []string {
	var tools []string
	for _, t := range w.doc.Inputs[input].Tools {
		tools = append(tools, w.toolIDs[t])
	}
	return tools
}

// ArtifactTypeMavenBundle is the artifact type of maven bundles (zip of a publication in maven repository layout).
const ArtifactTypeMavenBundle = "maven-bundle"

// artifactPurpose returns the SPDX 3 software purpose of a released file: native binaries are executables, jars /
// bundles / zips archives, bundle files by their extension.
func artifactPurpose(a DistributionArtifact) string {
	name := strings.ToLower(a.Name)
	switch {
	case a.Type == ArtifactTypeMavenBundle:
		return "archive"
	case a.Type == "binary" && a.Format == "":
		return "executable"
	case slices.ContainsFunc([]string{".jar", ".war", ".ear", ".aar", ".zip", ".tar.gz", ".tgz"}, func(ext string) bool { return strings.HasSuffix(name, ext) }):
		return "archive"
	case strings.HasSuffix(name, ".pom") || strings.HasSuffix(name, ".module"):
		return "manifest"
	case a.Type == "binary":
		return "executable"
	default:
		return "other"
	}
}

// spdxLicenseExpression converts a license statement into an SPDX license expression, free-text names become
// `LicenseRef-<sanitized name>`.
func spdxLicenseExpression(l *License) string {
	if l.Kind == "name" {
		return "LicenseRef-" + strings.Trim(licenseRefSanitizer.ReplaceAllString(l.Value, "-"), "-")
	}
	return l.Value
}

// spdxExternalRefType maps a CycloneDX external reference type to the SPDX 3 ExternalRefType vocabulary. Types
// without an equivalent become `other` with the CycloneDX type as comment.
func spdxExternalRefType(cdxType string) (string, string) {
	switch cdxType {
	case "vcs":
		return "vcs", ""
	case "issue-tracker":
		return "issueTracker", ""
	case "website":
		return "altWebPage", ""
	case "distribution", "distribution-intake":
		return "altDownloadLocation", ""
	case "mailing-list":
		return "mailingList", ""
	case "social":
		return "socialMedia", ""
	case "chat":
		return "chat", ""
	case "documentation":
		return "documentation", ""
	case "support":
		return "support", ""
	case "license":
		return "license", ""
	case "build-system":
		return "buildSystem", ""
	case "build-meta":
		return "buildMeta", ""
	case "release-notes":
		return "releaseNotes", ""
	case "advisories":
		return "securityAdvisory", ""
	case "security-contact":
		return "securityPolicy", ""
	case "vulnerability-assertion", "exploitability-statement":
		return "vulnerabilityExploitabilityAssessment", ""
	case "source-distribution":
		return "sourceArtifact", ""
	case "static-analysis-report":
		return "staticAnalysisReport", ""
	case "dynamic-analysis-report":
		return "dynamicAnalysisReport", ""
	case "runtime-analysis-report":
		return "runtimeAnalysisReport", ""
	case "component-analysis-report":
		return "componentAnalysisReport", ""
	case "quality-metrics":
		return "metrics", ""
	case "certification-report":
		return "certificationReport", ""
	case "attestation":
		return "secureSoftwareAttestation", ""
	default:
		return "other", "cyclonedx externalReference type: " + cdxType
	}
}

// spdxPurpose maps a CycloneDX component type to an SPDX 3 software purpose.
func spdxPurpose(cdxType string) string {
	switch cdxType {
	case "application", "library", "framework", "container", "firmware", "device", "file", "data", "platform":
		return cdxType
	case "operating-system":
		return "operatingSystem"
	case "device-driver":
		return "deviceDriver"
	case "":
		return ""
	default:
		return "other"
	}
}

// spdxHashAlgorithm maps a CycloneDX hash algorithm to the SPDX 3 HashAlgorithm vocabulary, empty if unsupported.
func spdxHashAlgorithm(cdxAlg string) string {
	switch strings.ToUpper(cdxAlg) {
	case "MD5":
		return "md5"
	case "SHA-1":
		return "sha1"
	case "SHA-256":
		return "sha256"
	case "SHA-384":
		return "sha384"
	case "SHA-512":
		return "sha512"
	case "SHA3-256":
		return "sha3_256"
	case "SHA3-384":
		return "sha3_384"
	case "SHA3-512":
		return "sha3_512"
	case "BLAKE2B-256":
		return "blake2b256"
	case "BLAKE2B-384":
		return "blake2b384"
	case "BLAKE2B-512":
		return "blake2b512"
	case "BLAKE3":
		return "blake3"
	default:
		return ""
	}
}

func contentType(format string) string {
	switch format {
	case "cyclonedx-json":
		return "application/vnd.cyclonedx+json"
	case "spdx-json":
		return "application/spdx+json"
	default:
		return "application/json"
	}
}
