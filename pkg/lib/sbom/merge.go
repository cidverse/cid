package sbom

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// CycloneDX identity evidence techniques used by the merge.
const (
	TechniqueManifestAnalysis = "manifest-analysis"
	TechniqueBinaryAnalysis   = "binary-analysis"
)

// RootKey is the identity key of the merged document's root package (the module).
const RootKey = "cid:root"

const (
	EdgeDependsOn = "dependsOn"
	EdgeContains  = "contains"
	// EdgeUsesTool links the root to a build-time tool (e.g. a GitHub Action used by the repository's workflows).
	EdgeUsesTool = "usesTool"
)

// Supplier agent types (SPDX 3 Agent subclasses).
const (
	SupplierOrganization = "Organization"
	SupplierPerson       = "Person"
	SupplierAgent        = "Agent"
)

// LifecycleBuild marks packages / files only used to build the module (CI tooling), not part of what it ships.
const LifecycleBuild = "build"

// scannerTools are tools that scan a directory / image instead of running inside the build.
var scannerTools = []string{"syft", "trivy", "scancode"}

// Input is one SBOM document to merge.
type Input struct {
	// Name is the document's file / release asset name, e.g. `syft-app.cdx.json`.
	Name string
	// SHA256 is the hex digest of Content.
	SHA256        string
	Format        string
	FormatVersion string
	Content       []byte
}

// Tool is an SBOM generator that produced one or more inputs.
type Tool struct {
	// ID is the stable tool key `<vendor>/<name>@<version>`.
	ID      string
	Vendor  string
	Name    string
	Version string
	Scanner bool
}

// Label returns the tool's display name, e.g. `syft 1.46.0`.
func (t *Tool) Label() string {
	return strings.TrimSpace(t.Name + " " + t.Version)
}

// MergedInput describes an input of the merged document.
type MergedInput struct {
	Name          string
	SHA256        string
	Format        string
	FormatVersion string
	// Tools are the IDs of the tools that generated the input.
	Tools []string
	// Scanner is true if a scanner (not a build plugin) generated the input.
	Scanner bool
	// Components is the number of components the input contributed.
	Components int
}

// Source records that an input reported a package, and how.
type Source struct {
	// Input is the index into Document.Inputs.
	Input     int
	Technique string
	// Confidence is the identity confidence (0..1) as reported by the input, nil if the input reports none: cid never
	// makes up a value.
	Confidence *float64
	// Value is a detection detail reported by the input, e.g. syft's cataloger name.
	Value string
	// Scope is the CycloneDX scope the input reported (required / optional / excluded), empty if none.
	Scope string
}

// License is a license statement with the inputs that made it.
type License struct {
	// Kind is `id` (SPDX license id), `name` (free text) or `expression` (SPDX license expression).
	Kind  string
	Value string
	// URL of the license text, if reported.
	URL string
	// Concluded is true for a concluded license (CycloneDX acknowledgement `concluded`), false for a declared one.
	Concluded bool
	// Inputs are the inputs that stated the license, empty for a license cid took from another source (Comment).
	Inputs []int
	// Comment describes where a license not stated by an input comes from, e.g. the published pom.
	Comment string
}

// ExternalRef is a CycloneDX external reference (type e.g. `vcs`, `website`, `issue-tracker`, `distribution`).
type ExternalRef struct {
	Type string
	URL  string
}

type Hash struct {
	Alg   string
	Value string
	// GitCommit marks a git commit id (the SHA of the commit object a GitHub Action is pinned to), not a content hash.
	GitCommit bool
}

// Package is a merged component.
type Package struct {
	Key     string
	Type    string
	Group   string
	Name    string
	Version string
	// PURL is the preferred purl spelling (first input), PURLs every distinct spelling reported by the inputs.
	PURL  string
	PURLs []string
	// Supplier is the supplier name (CycloneDX `supplier`, falling back to `publisher`), SupplierType its SPDX 3 agent
	// type: SupplierOrganization (default), SupplierPerson or SupplierAgent (unknown which, e.g. a GitHub account).
	Supplier     string
	SupplierType string
	// SupplierURL is the supplier's web address (e.g. the repository namespace), optional.
	SupplierURL string
	Description string
	Copyright   string
	// Comment is a free text note on the package, e.g. the steps a build tool ran in.
	Comment string
	// File marks a file (CycloneDX component type `file`, e.g. a workflow or jar syft found packages in), not a package;
	// Name is its path relative to MergeOptions.BaseDir.
	File bool
	// Lifecycle is LifecycleBuild for CI tooling every reporting input classifies as build-time (isBuildTime), empty
	// for what the module ships.
	Lifecycle    string
	ExternalRefs []ExternalRef
	CPEs         []string
	Hashes       []Hash
	Licenses     []*License
	Properties   []CdxProperty
	Sources      []Source

	// hashInputs / repositoryInputs record which inputs reported a hash value / purl repository_url, for conflicts
	hashInputs       map[Hash][]int
	repositoryInputs map[string][]int
	// buildTimeInputs counts the inputs that report the package as build-time tooling
	buildTimeInputs int
}

// SourceInputs returns the indices of the inputs that reported the package, in order.
func (p *Package) SourceInputs() []int {
	var inputs []int
	for _, s := range p.Sources {
		if !slices.Contains(inputs, s.Input) {
			inputs = append(inputs, s.Input)
		}
	}
	return inputs
}

// Scope returns the merged CycloneDX scope: required wins over optional over excluded.
func (p *Package) Scope() string {
	best := ""
	rank := map[string]int{"": 0, "excluded": 1, "optional": 2, "required": 3}
	for _, s := range p.Sources {
		if rank[s.Scope] > rank[best] {
			best = s.Scope
		}
	}
	return best
}

// Edge is a relationship between two packages with the inputs that reported it.
type Edge struct {
	From   string
	To     string
	Type   string
	Inputs []int
	// Inferred edges were not reported by any input: cid links packages without any relationship to the root
	// (`contains`, e.g. a jar syft found on disk, or `usesTool` for build-time tooling), so every package is reachable
	// from the root.
	Inferred bool
	// Scope is the lifecycle the relationship applies to (LifecycleBuild), empty for all.
	Scope string
}

// BuildTool is a tool that ran in the jobs producing the module's release inputs (cid's audit log, cid itself): recorded
// as a build-time package the root `usesTool`, whether or not an input SBOM reports it.
type BuildTool struct {
	Name    string
	Version string
	// PURL identifies the tool (e.g. `pkg:oci/<name>@sha256:<digest>?repository_url=...`), empty if unknown: the tool is
	// then identified by name and version.
	PURL   string
	Hashes []Hash
	// Supplier / SupplierType / SupplierURL describe who supplies the tool, optional.
	Supplier     string
	SupplierType string
	SupplierURL  string
	// Comment is a free text note, e.g. the steps the tool ran in.
	Comment string
}

// DistributionArtifact is a released file of the module, the SBOM's subject: recorded as distribution artifact of the
// root package, named like the release attestation names its subjects.
type DistributionArtifact struct {
	// Name is the release asset name, or the maven repository path for files of a maven bundle.
	Name   string
	SHA256 string
	// Type and Format are the artifact type / format (e.g. `binary` / `jar`, `maven-bundle` / `zip`), empty for bundle files.
	Type   string
	Format string
	// Bundle is the release asset name of the maven bundle the file was taken from, empty otherwise.
	Bundle string
}

// Document is the merged SBOM.
type Document struct {
	Name     string
	Version  string
	Inputs   []MergedInput
	Tools    []*Tool
	Packages []*Package
	Edges    []*Edge
	// Artifacts are the module's released files, set by the caller after the merge (not part of the inputs).
	Artifacts []DistributionArtifact

	packages map[string]*Package
	edges    map[string]*Edge
}

// Package returns the package with the given key, nil if unknown.
func (d *Document) Package(key string) *Package {
	return d.packages[key]
}

// Tool returns the tool with the given ID, nil if unknown.
func (d *Document) Tool(id string) *Tool {
	for _, t := range d.Tools {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// InputTools returns the IDs of the tools behind the given inputs, deduplicated, in input order.
func (d *Document) InputTools(inputs []int) []string {
	var tools []string
	for _, i := range inputs {
		for _, t := range d.Inputs[i].Tools {
			if !slices.Contains(tools, t) {
				tools = append(tools, t)
			}
		}
	}
	return tools
}

// MergeOptions describe the merged document's root package.
type MergeOptions struct {
	// Name of the root package, usually the module name.
	Name string
	// Version of the root package, usually the release version, may be empty.
	Version string
	// RootLicenses are the module's licenses from its published metadata (e.g. the pom of its maven bundle), optional;
	// added to the root with their Comment as source.
	RootLicenses []License
	// RootSupplier / RootSupplierType / RootSupplierURL / RootCopyright describe the module from its own metadata
	// (configuration / repository, license file), optional.
	RootSupplier     string
	RootSupplierType string
	RootSupplierURL  string
	RootCopyright    string
	// RuntimeDependencies are the module's published runtime dependencies as version-less maven purls
	// (`pkg:maven/<group>/<artifact>`, from the published pom: scope compile / runtime), nil if unknown. With them, the
	// root's direct maven dependencies not in the list (Gradle compileOnly / annotationProcessor, Maven provided / test)
	// and everything only reachable through them are build-time.
	RuntimeDependencies []string
	// PinnedCommits are the commits packages are pinned to by identity key (e.g. GitHub Actions, SyftPinnedCommits),
	// added as git commit hashes.
	PinnedCommits map[string][]string
	// RootHashes are the hashes of the module's primary published file (e.g. the jar of its maven publication), optional.
	RootHashes []Hash
	// RootPURL is the purl the module is published under (e.g. from the pom of its maven bundle), optional. It wins over
	// the purl of the build plugin's subject, which may use other coordinates (cyclonedx-gradle-plugin: project name).
	RootPURL string
	// BaseDir is the directory the inputs were generated in (the module directory): absolute file paths below it become
	// relative, so no runner path ends up in the SBOM.
	BaseDir string
	// BuildTools are the tools that ran in the jobs producing the module's release inputs (cid's audit log, cid itself),
	// added as build-time packages the root uses.
	BuildTools []BuildTool
}

type parsedInput struct {
	input   Input
	bom     *CdxBOM
	tools   []*Tool
	scanner bool
}

// MergeCycloneDX merges CycloneDX and syft-json (Input.Format FormatSyftJSON, SyftJSONToCycloneDX) documents into one
// Document. Components are identified by their normalized purl
// (NormalizePURL, falling back to group/name/version), dependency graphs are joined, and every package, license and
// edge keeps the inputs that reported it. Build plugin inputs are processed before scanner inputs, so their values win
// for single-valued fields (name, version, type).
func MergeCycloneDX(opts MergeOptions, inputs []Input) (*Document, error) {
	var parsed []parsedInput
	pinned := map[string][]string{}
	addPinned := func(commits map[string][]string) {
		for key, values := range commits {
			for _, commit := range values {
				if !slices.Contains(pinned[key], commit) {
					pinned[key] = append(pinned[key], commit)
				}
			}
		}
	}
	addPinned(opts.PinnedCommits)
	for _, in := range inputs {
		var bom *CdxBOM
		var err error
		if in.Format == FormatSyftJSON {
			bom, err = SyftJSONToCycloneDX(in.Content)
			if err == nil {
				var commits map[string][]string
				commits, err = SyftPinnedCommits(in.Content)
				addPinned(commits)
			}
		} else {
			bom, err = ParseCycloneDX(in.Content)
		}
		if err != nil {
			return nil, fmt.Errorf("input %s: %w", in.Name, err)
		}
		p := parsedInput{input: in, bom: bom, tools: inputTools(bom)}
		for _, t := range p.tools {
			p.scanner = p.scanner || t.Scanner
		}
		parsed = append(parsed, p)
	}
	sort.SliceStable(parsed, func(i, j int) bool {
		if parsed[i].scanner != parsed[j].scanner {
			return !parsed[i].scanner
		}
		return parsed[i].input.Name < parsed[j].input.Name
	})

	doc := &Document{
		Name:     opts.Name,
		Version:  opts.Version,
		packages: map[string]*Package{},
		edges:    map[string]*Edge{},
	}
	// the root is the module: a unique build plugin subject (e.g. the gradle / maven project) is the module itself
	root := &Package{Key: RootKey, Name: opts.Name, Version: opts.Version, PURL: opts.RootPURL,
		Supplier: opts.RootSupplier, SupplierType: opts.RootSupplierType, SupplierURL: opts.RootSupplierURL, Copyright: opts.RootCopyright,
		Hashes: slices.Clone(opts.RootHashes)}
	if opts.RootPURL != "" {
		root.PURLs = []string{opts.RootPURL}
	}
	for _, license := range opts.RootLicenses {
		l := license
		l.Inputs = nil
		root.Licenses = append(root.Licenses, &l)
	}
	doc.packages[RootKey] = root
	rootAlias := buildSubjectKey(parsed)

	for i, p := range parsed {
		merged := MergedInput{
			Name:          p.input.Name,
			SHA256:        p.input.SHA256,
			Format:        p.input.Format,
			FormatVersion: p.input.FormatVersion,
			Scanner:       p.scanner,
		}
		for _, t := range p.tools {
			if doc.Tool(t.ID) == nil {
				doc.Tools = append(doc.Tools, t)
			}
			merged.Tools = append(merged.Tools, t.ID)
		}
		doc.Inputs = append(doc.Inputs, merged)

		refs := map[string]string{}
		seen := map[string]bool{}
		fileHashes := inputFileHashes(p.bom.Components, opts.BaseDir)
		var add func(c CdxComponent, parent string)
		add = func(c CdxComponent, parent string) {
			key := ComponentKey(c)
			if c.Type == "file" {
				c.Name = relativePath(c.Name, opts.BaseDir)
				key = "file:" + c.Name
			} else if len(c.Hashes) == 0 {
				// an archive package (e.g. syft's gradle-wrapper) is the file it was found as: that file's hashes are its own
				c.Hashes = fileHashes[archivePath(c)]
			}
			if key == "" {
				return
			}
			if rootAlias != "" && key == rootAlias {
				key = RootKey
			}
			doc.addComponent(i, p.scanner, key, c)
			seen[key] = true
			if c.BOMRef != "" {
				refs[c.BOMRef] = key
			}
			if parent != "" && parent != key {
				doc.addEdge(parent, key, EdgeContains, i)
			}
			for _, nested := range c.Components {
				add(nested, key)
			}
		}

		// the input's subject: a real package (e.g. a maven / gradle project) becomes part of the root, a subject without
		// purl (e.g. syft's scanned directory) is the root itself
		if p.bom.Metadata != nil && p.bom.Metadata.Component != nil {
			subject := *p.bom.Metadata.Component
			if _, ok := NormalizePURL(subject.PURL); ok {
				add(subject, RootKey)
			} else {
				if subject.BOMRef != "" {
					refs[subject.BOMRef] = RootKey
				}
				for _, nested := range subject.Components {
					add(nested, RootKey)
				}
			}
		}
		for _, c := range p.bom.Components {
			add(c, "")
		}
		doc.Inputs[i].Components = len(seen)

		for _, dep := range p.bom.Dependencies {
			from, ok := refs[dep.Ref]
			if !ok {
				continue
			}
			for _, ref := range dep.DependsOn {
				if to, ok := refs[ref]; ok && to != from {
					doc.addEdge(from, to, EdgeDependsOn, i)
				}
			}
		}
	}

	if conflicts := doc.conflicts(); len(conflicts) > 0 {
		return nil, &ConflictError{Conflicts: conflicts}
	}
	for key, commits := range pinned {
		if pkg := doc.packages[key]; pkg != nil {
			for _, commit := range commits {
				hash := Hash{Alg: "SHA-1", Value: strings.ToLower(commit), GitCommit: true}
				if len(commit) == 64 {
					hash.Alg = "SHA-256" // sha256 object format repository
				}
				if !slices.Contains(pkg.Hashes, hash) {
					pkg.Hashes = append(pkg.Hashes, hash)
				}
			}
		}
	}
	for _, pkg := range doc.packages {
		if pkg.Key != RootKey && pkg.buildTimeInputs > 0 && pkg.buildTimeInputs == len(pkg.SourceInputs()) {
			pkg.Lifecycle = LifecycleBuild
		}
		// a GitHub repository (action) is supplied by the account owning it, the purl namespace by definition; a maven
		// package by the owner of its groupId (Maven Central verifies namespace ownership)
		if pkg.Supplier == "" {
			if owner := githubOwner(pkg.PURL); owner != "" {
				pkg.Supplier, pkg.SupplierType = owner, SupplierAgent
			} else if namespace := mavenNamespace(pkg.PURL); namespace != "" {
				if supplier, ok := knownMavenSuppliers[namespace]; ok {
					pkg.Supplier, pkg.SupplierType, pkg.SupplierURL = supplier.name, SupplierOrganization, supplier.url
				} else {
					pkg.Supplier, pkg.SupplierType = namespace, SupplierAgent
				}
			}
		}
	}
	doc.addBuildTools(opts.BuildTools)
	if opts.RuntimeDependencies != nil {
		doc.classifyBuildDependencies(opts.RuntimeDependencies)
	}
	doc.linkUnreachable()
	if root.Type == "" {
		root.Type = "application"
	}

	// stable output order: root first, then by key
	for _, pkg := range doc.packages {
		doc.Packages = append(doc.Packages, pkg)
	}
	sort.Slice(doc.Packages, func(i, j int) bool {
		if (doc.Packages[i].Key == RootKey) != (doc.Packages[j].Key == RootKey) {
			return doc.Packages[i].Key == RootKey
		}
		return doc.Packages[i].Key < doc.Packages[j].Key
	})
	for _, edge := range doc.edges {
		doc.Edges = append(doc.Edges, edge)
	}
	sort.Slice(doc.Edges, func(i, j int) bool {
		a, b := doc.Edges[i], doc.Edges[j]
		if a.From != b.From {
			return a.From < b.From
		}
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		return a.To < b.To
	})

	return doc, nil
}

// Conflict is a contradiction between inputs that the merge refuses to resolve: the same package with different hash
// values for one algorithm (a different artifact, or tampering), or resolved from different repositories (dependency
// confusion).
type Conflict struct {
	Package string
	// Kind is `hash` or `repository`.
	Kind string
	// Values maps each conflicting value (`<alg>:<hash>` or the repository url) to the names of the inputs reporting it.
	Values map[string][]string
}

func (c Conflict) String() string {
	values := make([]string, 0, len(c.Values))
	for value := range c.Values {
		values = append(values, value)
	}
	sort.Strings(values)
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, fmt.Sprintf("%s (%s)", value, strings.Join(c.Values[value], ", ")))
	}
	return fmt.Sprintf("%s: conflicting %s: %s", c.Package, c.Kind, strings.Join(parts, " vs "))
}

// ConflictError is returned by MergeCycloneDX if the inputs contradict each other.
type ConflictError struct {
	Conflicts []Conflict
}

func (e *ConflictError) Error() string {
	lines := make([]string, 0, len(e.Conflicts))
	for _, c := range e.Conflicts {
		lines = append(lines, c.String())
	}
	return fmt.Sprintf("%d sbom conflict(s): %s", len(e.Conflicts), strings.Join(lines, "; "))
}

// conflicts returns all hash and repository conflicts, sorted by package and kind.
func (d *Document) conflicts() []Conflict {
	inputNames := func(inputs []int) []string {
		names := make([]string, 0, len(inputs))
		for _, i := range inputs {
			names = append(names, d.Inputs[i].Name)
		}
		return names
	}

	var conflicts []Conflict
	for key, pkg := range d.packages {
		byAlg := map[string]map[string][]string{}
		for hash, inputs := range pkg.hashInputs {
			if byAlg[hash.Alg] == nil {
				byAlg[hash.Alg] = map[string][]string{}
			}
			byAlg[hash.Alg][hash.Alg+":"+hash.Value] = inputNames(inputs)
		}
		for _, values := range byAlg {
			if len(values) > 1 {
				conflicts = append(conflicts, Conflict{Package: key, Kind: "hash", Values: values})
			}
		}

		if len(pkg.repositoryInputs) > 1 {
			values := map[string][]string{}
			for repository, inputs := range pkg.repositoryInputs {
				values[repository] = inputNames(inputs)
			}
			conflicts = append(conflicts, Conflict{Package: key, Kind: "repository", Values: values})
		}
	}
	sort.Slice(conflicts, func(i, j int) bool {
		if conflicts[i].Package != conflicts[j].Package {
			return conflicts[i].Package < conflicts[j].Package
		}
		return conflicts[i].String() < conflicts[j].String()
	})
	return conflicts
}

// linkUnreachable adds an inferred root `contains` edge for every package no relationship leads to from the root,
// e.g. packages syft found on disk that no input placed in the dependency graph. Packages without incoming edges are
// linked first, so a subtree only gets its top linked (cycles are linked at an arbitrary member). The edge carries the
// inputs that reported the package.
func (d *Document) linkUnreachable() {
	next := map[string][]string{}
	incoming := map[string]bool{}
	for _, edge := range d.edges {
		next[edge.From] = append(next[edge.From], edge.To)
		incoming[edge.To] = true
	}

	reachable := map[string]bool{}
	visit := func(start string) {
		reachable[start] = true
		queue := []string{start}
		for len(queue) > 0 {
			key := queue[0]
			queue = queue[1:]
			for _, to := range next[key] {
				if !reachable[to] {
					reachable[to] = true
					queue = append(queue, to)
				}
			}
		}
	}
	visit(RootKey)

	keys := make([]string, 0, len(d.packages))
	for key := range d.packages {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, topOnly := range []bool{true, false} {
		for _, key := range keys {
			if reachable[key] || (topOnly && incoming[key]) {
				continue
			}
			inputs := d.packages[key].SourceInputs()
			if len(inputs) == 0 {
				continue
			}
			// build-time tooling is used, not shipped: a GitHub Action is a tool of the build, a workflow file part of it
			pkg := d.packages[key]
			typ := EdgeContains
			if pkg.Lifecycle == LifecycleBuild && !pkg.File {
				typ = EdgeUsesTool
			}
			for _, input := range inputs {
				d.addEdge(RootKey, key, typ, input)
			}
			edge := d.edges[RootKey+"\x00"+typ+"\x00"+key]
			edge.Inferred = true
			edge.Scope = pkg.Lifecycle
			visit(key)
		}
	}
}

// addBuildTools adds the tools cid recorded as build-time packages the root uses (`usesTool`, scope build): identified by
// their purl (an input may report the same package), else by name and version. A package an input reports as shipped
// keeps its lifecycle, the tool relationship is added anyway.
func (d *Document) addBuildTools(tools []BuildTool) {
	for _, tool := range tools {
		key, ok := NormalizePURL(tool.PURL)
		if !ok {
			if tool.Name == "" {
				continue
			}
			key = "tool:" + tool.Name
			if tool.Version != "" {
				key += "@" + tool.Version
			}
		}
		if key == RootKey {
			continue
		}

		pkg, exists := d.packages[key]
		if !exists {
			pkg = &Package{Key: key, Lifecycle: LifecycleBuild}
			d.packages[key] = pkg
		}
		pkg.Type = firstNonEmpty(pkg.Type, "application")
		pkg.Name = firstNonEmpty(pkg.Name, tool.Name)
		pkg.Version = firstNonEmpty(pkg.Version, tool.Version)
		if tool.PURL != "" {
			pkg.PURL = firstNonEmpty(pkg.PURL, tool.PURL)
			if !slices.Contains(pkg.PURLs, tool.PURL) {
				pkg.PURLs = append(pkg.PURLs, tool.PURL)
			}
		}
		if pkg.Supplier == "" && tool.Supplier != "" {
			pkg.Supplier, pkg.SupplierType, pkg.SupplierURL = tool.Supplier, tool.SupplierType, tool.SupplierURL
		}
		for _, hash := range tool.Hashes {
			if !slices.Contains(pkg.Hashes, hash) {
				pkg.Hashes = append(pkg.Hashes, hash)
			}
		}
		pkg.Comment = firstNonEmpty(pkg.Comment, tool.Comment)

		id := RootKey + "\x00" + EdgeUsesTool + "\x00" + key
		if _, ok := d.edges[id]; !ok {
			d.edges[id] = &Edge{From: RootKey, To: key, Type: EdgeUsesTool, Scope: LifecycleBuild}
		}
	}
}

func (d *Document) addComponent(input int, scanner bool, key string, c CdxComponent) {
	pkg, ok := d.packages[key]
	if !ok {
		pkg = &Package{Key: key}
		d.packages[key] = pkg
	}

	// single-valued fields: first input wins (build plugins come first)
	pkg.Type = firstNonEmpty(pkg.Type, c.Type)
	pkg.Group = firstNonEmpty(pkg.Group, c.Group)
	pkg.Name = firstNonEmpty(pkg.Name, c.Name)
	pkg.Version = firstNonEmpty(pkg.Version, c.Version)
	pkg.PURL = firstNonEmpty(pkg.PURL, c.PURL)
	if c.Supplier != nil {
		pkg.Supplier = firstNonEmpty(pkg.Supplier, c.Supplier.Name)
	}
	pkg.Supplier = firstNonEmpty(pkg.Supplier, c.Publisher)
	pkg.Description = firstNonEmpty(pkg.Description, c.Description)
	pkg.Copyright = firstNonEmpty(pkg.Copyright, c.Copyright)
	pkg.File = pkg.File || c.Type == "file"
	for _, ref := range c.ExternalReferences {
		external := ExternalRef{Type: ref.Type, URL: ref.URL}
		if ref.URL != "" && !slices.Contains(pkg.ExternalRefs, external) {
			pkg.ExternalRefs = append(pkg.ExternalRefs, external)
		}
	}

	if c.PURL != "" && !slices.Contains(pkg.PURLs, c.PURL) {
		pkg.PURLs = append(pkg.PURLs, c.PURL)
	}
	if repository := PURLRepository(c.PURL); repository != "" {
		if pkg.repositoryInputs == nil {
			pkg.repositoryInputs = map[string][]int{}
		}
		if !slices.Contains(pkg.repositoryInputs[repository], input) {
			pkg.repositoryInputs[repository] = append(pkg.repositoryInputs[repository], input)
		}
	}

	// multi-valued fields: union
	if c.CPE != "" && !slices.Contains(pkg.CPEs, c.CPE) {
		pkg.CPEs = append(pkg.CPEs, c.CPE)
	}
	for _, h := range c.Hashes {
		hash := Hash{Alg: strings.ToUpper(h.Alg), Value: strings.ToLower(h.Content)}
		if hash.Alg == "" || hash.Value == "" {
			continue
		}
		if !slices.Contains(pkg.Hashes, hash) {
			pkg.Hashes = append(pkg.Hashes, hash)
		}
		if pkg.hashInputs == nil {
			pkg.hashInputs = map[Hash][]int{}
		}
		if !slices.Contains(pkg.hashInputs[hash], input) {
			pkg.hashInputs[hash] = append(pkg.hashInputs[hash], input)
		}
	}
	for _, entry := range c.Licenses {
		license := License{Concluded: entry.Acknowledgement == "concluded"}
		switch {
		case entry.Expression != "":
			license.Kind, license.Value = "expression", entry.Expression
		case entry.License != nil && entry.License.ID != "":
			license.Kind, license.Value = "id", entry.License.ID
		case entry.License != nil && entry.License.Name != "":
			license.Kind, license.Value = "name", entry.License.Name
		default:
			continue
		}
		if entry.License != nil {
			license.URL = entry.License.URL
			license.Concluded = license.Concluded || entry.License.Acknowledgement == "concluded"
		}
		pkg.addLicense(license, input)
	}
	for _, prop := range c.Properties {
		if !slices.Contains(pkg.Properties, prop) {
			pkg.Properties = append(pkg.Properties, prop)
		}
	}

	// evidence: once per input
	for _, s := range pkg.Sources {
		if s.Input == input {
			return
		}
	}
	pkg.Sources = append(pkg.Sources, componentSource(input, scanner, c))
	if isBuildTime(c) {
		pkg.buildTimeInputs++
	}
}

// classifyBuildDependencies marks the root's direct maven dependencies that are no published runtime dependency, and
// everything only reachable through them, as build-time; their root edges get the build scope.
func (d *Document) classifyBuildDependencies(runtime []string) {
	next := map[string][]string{}
	var direct []*Edge
	for _, edge := range d.edges {
		if edge.Type != EdgeDependsOn {
			continue
		}
		next[edge.From] = append(next[edge.From], edge.To)
		if edge.From == RootKey {
			direct = append(direct, edge)
		}
	}
	reach := func(starts []string) map[string]bool {
		seen := map[string]bool{}
		queue := slices.Clone(starts)
		for len(queue) > 0 {
			key := queue[0]
			queue = queue[1:]
			if seen[key] {
				continue
			}
			seen[key] = true
			queue = append(queue, next[key]...)
		}
		return seen
	}

	var runtimeStarts, buildStarts []string
	for _, edge := range direct {
		if !strings.HasPrefix(edge.To, "pkg:maven/") || slices.Contains(runtime, versionlessKey(edge.To)) {
			runtimeStarts = append(runtimeStarts, edge.To)
			continue
		}
		buildStarts = append(buildStarts, edge.To)
		edge.Scope = LifecycleBuild
	}
	runtimeReach := reach(runtimeStarts)
	for key := range reach(buildStarts) {
		if !runtimeReach[key] && key != RootKey {
			d.packages[key].Lifecycle = LifecycleBuild
		}
	}
}

// versionlessKey strips version, qualifiers and subpath from an identity key: `pkg:maven/org.slf4j/slf4j-api@2.0.20` ->
// `pkg:maven/org.slf4j/slf4j-api`.
func versionlessKey(key string) string {
	key, _, _ = strings.Cut(key, "#")
	key, _, _ = strings.Cut(key, "?")
	if i := strings.LastIndex(key, "@"); i > strings.LastIndex(key, "/") {
		key = key[:i]
	}
	return key
}

// inputFileHashes returns the hashes of an input's file components (recursively) by module-relative path.
func inputFileHashes(components []CdxComponent, baseDir string) map[string][]CdxHash {
	hashes := map[string][]CdxHash{}
	var walk func(components []CdxComponent)
	walk = func(components []CdxComponent) {
		for _, c := range components {
			if c.Type == "file" && len(c.Hashes) > 0 {
				hashes[relativePath(c.Name, baseDir)] = c.Hashes
			}
			walk(c.Components)
		}
	}
	walk(components)
	return hashes
}

// archivePath returns the module-relative path of the archive a package is (syft `syft:metadata:virtualPath`, e.g.
// `/gradle/wrapper/gradle-wrapper.jar`), empty for packages inside an archive (`outer.jar:inner.jar`) or without one.
func archivePath(c CdxComponent) string {
	for _, prop := range c.Properties {
		if prop.Name == "syft:metadata:virtualPath" && !strings.Contains(prop.Value, ":") {
			return strings.TrimPrefix(prop.Value, "/")
		}
	}
	return ""
}

// knownMavenSuppliers are the suppliers of maven namespaces that are no real groupId: syft names wrapper jars without
// maven metadata `pkg:maven/<name>/<name>`.
var knownMavenSuppliers = map[string]struct{ name, url string }{
	"gradle-wrapper": {name: "Gradle", url: "https://gradle.org"},
}

// mavenNamespace returns the groupId of a `pkg:maven/<groupId>/<artifactId>` purl, empty for other purls.
func mavenNamespace(purl string) string {
	key, ok := NormalizePURL(purl)
	if !ok {
		return ""
	}
	rest, found := strings.CutPrefix(key, "pkg:maven/")
	if !found {
		return ""
	}
	namespace, _, found := strings.Cut(rest, "/")
	if !found {
		return ""
	}
	return namespace
}

// githubOwner returns the owning account of a `pkg:github/<owner>/<repo>` or `pkg:githubactions/<owner>/<repo>` purl,
// empty for other purls.
func githubOwner(purl string) string {
	key, ok := NormalizePURL(purl)
	if !ok {
		return ""
	}
	rest, found := strings.CutPrefix(key, "pkg:github/")
	if !found {
		rest, found = strings.CutPrefix(key, "pkg:githubactions/")
	}
	if !found {
		return ""
	}
	owner, _, found := strings.Cut(rest, "/")
	if !found {
		return ""
	}
	return owner
}

// buildTimeSyftTypes are syft package types of CI tooling: actions / reusable workflows used by GitHub workflows.
var buildTimeSyftTypes = []string{"github-action", "github-action-workflow"}

// buildTimePURLTypes are purl types that only exist as build tooling.
var buildTimePURLTypes = []string{"pkg:githubactions/"}

// buildTimePaths are module-relative paths of build tooling: GitHub workflows / composite actions and the Gradle /
// Maven wrappers.
var buildTimePaths = []string{".github/", "gradle/wrapper/", ".mvn/wrapper/"}

// isBuildTime reports whether a component is build-time tooling instead of something the module ships, a fixed rule
// as scanners report it as a regular package of the scanned directory: GitHub Actions / reusable workflows (syft
// `syft:package:type`, purl type `githubactions`), files below buildTimePaths and packages syft found in them
// (`syft:metadata:virtualPath` / `syft:location:<n>:path`, e.g. the gradle-wrapper jar).
func isBuildTime(c CdxComponent) bool {
	if c.Type == "file" {
		return isBuildTimePath(c.Name)
	}
	if slices.ContainsFunc(buildTimePURLTypes, func(prefix string) bool { return strings.HasPrefix(strings.ToLower(c.PURL), prefix) }) {
		return true
	}
	located, onlyBuildPaths := false, true
	for _, prop := range c.Properties {
		switch {
		case prop.Name == "syft:package:type" && slices.Contains(buildTimeSyftTypes, prop.Value):
			return true
		case prop.Name == "syft:metadata:virtualPath" || (strings.HasPrefix(prop.Name, "syft:location:") && strings.HasSuffix(prop.Name, ":path")):
			located = true
			// found anywhere else too: not only build tooling
			onlyBuildPaths = onlyBuildPaths && isBuildTimePath(strings.TrimPrefix(prop.Value, "/"))
		}
	}
	return located && onlyBuildPaths
}

func isBuildTimePath(path string) bool {
	return slices.ContainsFunc(buildTimePaths, func(prefix string) bool { return strings.HasPrefix(path, prefix) })
}

// addLicense records a license statement of an input, identified by kind, value and declared / concluded.
func (p *Package) addLicense(license License, input int) {
	for _, l := range p.Licenses {
		if l.Kind == license.Kind && l.Value == license.Value && l.Concluded == license.Concluded {
			l.URL = firstNonEmpty(l.URL, license.URL)
			if !slices.Contains(l.Inputs, input) {
				l.Inputs = append(l.Inputs, input)
			}
			return
		}
	}
	license.Inputs = []int{input}
	p.Licenses = append(p.Licenses, &license)
}

// DeclaredLicenses returns the package's declared (not concluded) licenses.
func (p *Package) DeclaredLicenses() []*License {
	var declared []*License
	for _, l := range p.Licenses {
		if !l.Concluded {
			declared = append(declared, l)
		}
	}
	return declared
}

func (d *Document) addEdge(from string, to string, typ string, input int) {
	id := from + "\x00" + typ + "\x00" + to
	edge, ok := d.edges[id]
	if !ok {
		edge = &Edge{From: from, To: to, Type: typ}
		d.edges[id] = edge
	}
	if !slices.Contains(edge.Inputs, input) {
		edge.Inputs = append(edge.Inputs, input)
	}
}

// componentSource takes technique, confidence and detail from the component's own identity evidence. Without evidence
// only the technique is classified: build plugins report resolved dependencies (manifest analysis), scanners
// distinguish manifests from archives / binaries via the cataloger name (syft: `syft:package:foundBy`, e.g.
// `java-archive-cataloger`), which becomes the detail. No confidence is set unless the input reports one.
func componentSource(input int, scanner bool, c CdxComponent) Source {
	source := Source{Input: input, Scope: c.Scope}
	if c.Evidence != nil {
		for _, identity := range c.Evidence.Identity {
			if len(identity.Methods) > 0 {
				method := identity.Methods[0]
				source.Technique = method.Technique
				source.Value = method.Value
				if method.Confidence != nil {
					confidence := *method.Confidence
					source.Confidence = &confidence
				}
				return source
			}
			if identity.Confidence != nil {
				confidence := *identity.Confidence
				source.Confidence = &confidence
			}
		}
	}

	source.Technique = TechniqueManifestAnalysis
	if !scanner {
		return source
	}
	for _, prop := range c.Properties {
		if prop.Name == "syft:package:foundBy" {
			source.Value = prop.Value
			if strings.Contains(prop.Value, "archive") || strings.Contains(prop.Value, "binary") {
				source.Technique = TechniqueBinaryAnalysis
			}
		}
	}
	return source
}

// inputTools returns the tools listed in the document's metadata, or a placeholder tool if it lists none.
func inputTools(bom *CdxBOM) []*Tool {
	var tools []*Tool
	if bom.Metadata != nil && bom.Metadata.Tools != nil {
		for _, c := range slices.Concat(bom.Metadata.Tools.Components, bom.Metadata.Tools.Services) {
			if c.Name == "" {
				continue
			}
			vendor := c.Group
			if vendor == "" && c.Supplier != nil {
				vendor = c.Supplier.Name
			}
			if vendor == "" {
				vendor = firstNonEmpty(c.Publisher, c.Author)
			}
			tool := &Tool{
				ID:      vendor + "/" + c.Name + "@" + c.Version,
				Vendor:  vendor,
				Name:    c.Name,
				Version: c.Version,
			}
			for _, scanner := range scannerTools {
				if strings.Contains(strings.ToLower(c.Name), scanner) {
					tool.Scanner = true
				}
			}
			tools = append(tools, tool)
		}
	}
	if len(tools) == 0 {
		tools = append(tools, &Tool{ID: "unknown", Name: "unknown"})
	}
	return tools
}

// buildSubjectKey returns the identity key of the build plugins' subject (metadata.component with purl) if all build
// plugin inputs agree on one, empty otherwise (no subject, or several projects: they stay packages of the root).
func buildSubjectKey(parsed []parsedInput) string {
	key := ""
	for _, p := range parsed {
		if p.scanner || p.bom.Metadata == nil || p.bom.Metadata.Component == nil {
			continue
		}
		subjectKey, ok := NormalizePURL(p.bom.Metadata.Component.PURL)
		if !ok {
			continue
		}
		if key != "" && key != subjectKey {
			return ""
		}
		key = subjectKey
	}
	return key
}

// relativePath returns path relative to base if it is below it, the cleaned path otherwise.
func relativePath(path string, base string) string {
	path = filepath.ToSlash(filepath.Clean(path))
	if base != "" {
		base = strings.TrimSuffix(filepath.ToSlash(filepath.Clean(base)), "/")
		if rel, ok := strings.CutPrefix(path, base+"/"); ok {
			return rel
		}
	}
	return strings.TrimPrefix(path, "./")
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
