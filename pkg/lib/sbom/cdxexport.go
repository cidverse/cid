package sbom

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

const CycloneDXVersion = "1.6"

// WriteCycloneDX serializes the document as CycloneDX 1.6 JSON for consumers that don't read SPDX 3. It only uses fields
// defined by the CycloneDX specification, no `properties` (neither cid's own nor those of the inputs): the SPDX 3
// master document (WriteSPDX3) is the complete one. Written: tools (metadata.tools), the module (metadata.component),
// components with type, group, name, version, purl (preferred spelling), description, first CPE, supplier, scope,
// hashes, licenses, external references and per-input identity evidence (evidence.identity, tools as `tool:<id>` refs), and dependencies. Not written: input
// documents, other purl spellings, further CPEs, license provenance, inferred edges (Edge.Inferred, as a dependency they
// would claim more than cid knows). `contains` edges become dependencies (CycloneDX has no containment outside of
// nesting).
func WriteCycloneDX(doc *Document, opts WriteOptions) ([]byte, error) {
	toolRef := func(id string) string { return "tool:" + id }

	tools := []CdxComponent{{Type: "application", BOMRef: toolRef("cid"), Group: "cidverse", Name: "cid", Version: opts.ToolVersion}}
	for _, t := range doc.Tools {
		tools = append(tools, CdxComponent{Type: "application", BOMRef: toolRef(t.ID), Group: t.Vendor, Name: t.Name, Version: t.Version})
	}

	bom := CdxBOM{
		BOMFormat:    "CycloneDX",
		SpecVersion:  CycloneDXVersion,
		SerialNumber: deterministicSerial(opts.Namespace),
		Version:      1,
		Metadata: &CdxMetadata{
			Timestamp: opts.Created.UTC().Format(time.RFC3339),
			Tools:     &CdxTools{Components: tools},
		},
	}

	for _, pkg := range doc.Packages {
		c := CdxComponent{
			Type:    firstNonEmpty(pkg.Type, "library"),
			BOMRef:  pkg.Key,
			Group:   pkg.Group,
			Name:    firstNonEmpty(pkg.Name, pkg.Key),
			Version: pkg.Version,
			PURL:    pkg.PURL,
		}
		c.Description = pkg.Description
		c.Copyright = pkg.Copyright
		for _, ref := range pkg.ExternalRefs {
			c.ExternalReferences = append(c.ExternalReferences, CdxExternalReference{URL: ref.URL, Type: ref.Type})
		}
		if pkg.Supplier != "" {
			c.Supplier = &CdxOrganization{Name: pkg.Supplier}
			if pkg.SupplierURL != "" {
				c.Supplier.URL = []string{pkg.SupplierURL}
			}
		}
		c.Scope = pkg.Scope()
		if pkg.Lifecycle == LifecycleBuild {
			c.Scope = "excluded" // not part of the runtime: build tooling, compileOnly dependencies
		}
		for _, h := range pkg.Hashes {
			if h.GitCommit {
				continue // a commit id is no hash of the component's content, which CycloneDX hashes are
			}
			c.Hashes = append(c.Hashes, CdxHash{Alg: h.Alg, Content: h.Value})
		}
		if len(pkg.CPEs) > 0 {
			c.CPE = pkg.CPEs[0]
		}
		c.Licenses = cdxLicenses(pkg.Licenses)

		field := "purl"
		if pkg.PURL == "" {
			field = "name"
		}
		var identities CdxIdentityList
		for _, s := range pkg.Sources {
			var refs []string
			for _, t := range doc.Inputs[s.Input].Tools {
				refs = append(refs, toolRef(t))
			}
			identity := CdxIdentity{Field: field, Tools: refs}
			// a CycloneDX method requires a confidence: only written when the input reported one
			if s.Confidence != nil {
				confidence := *s.Confidence
				identity.Methods = []CdxMethod{{Technique: s.Technique, Confidence: &confidence, Value: s.Value}}
			}
			identities = append(identities, identity)
		}
		if len(identities) > 0 {
			c.Evidence = &CdxEvidence{Identity: identities}
		}
		if pkg.Key == RootKey {
			bom.Metadata.Component = &c
			continue
		}

		bom.Components = append(bom.Components, c)
	}

	// edges are sorted by source, so each ref's dependencies are contiguous
	for _, edge := range doc.Edges {
		if edge.Inferred || edge.Type == EdgeUsesTool {
			continue // a build tool is no dependency (its component has scope excluded)
		}
		last := len(bom.Dependencies) - 1
		if last < 0 || bom.Dependencies[last].Ref != edge.From {
			bom.Dependencies = append(bom.Dependencies, CdxDependency{Ref: edge.From})
			last++
		}
		if !slices.Contains(bom.Dependencies[last].DependsOn, edge.To) {
			bom.Dependencies[last].DependsOn = append(bom.Dependencies[last].DependsOn, edge.To)
		}
	}

	return json.MarshalIndent(bom, "", "  ")
}

// cdxLicenses converts license statements: CycloneDX allows either license objects or a single expression. License ids
// and names win, an expression is only written if there are none (the first one); the SPDX 3 document keeps all.
func cdxLicenses(licenses []*License) []CdxLicenseEntry {
	var objects, expressions []CdxLicenseEntry
	for _, l := range licenses {
		acknowledgement := "declared"
		if l.Concluded {
			acknowledgement = "concluded"
		}
		switch l.Kind {
		case "id":
			objects = append(objects, CdxLicenseEntry{License: &CdxLicense{ID: l.Value, URL: l.URL, Acknowledgement: acknowledgement}})
		case "name":
			objects = append(objects, CdxLicenseEntry{License: &CdxLicense{Name: l.Value, URL: l.URL, Acknowledgement: acknowledgement}})
		case "expression":
			expressions = append(expressions, CdxLicenseEntry{Expression: l.Value, Acknowledgement: acknowledgement})
		}
	}
	if len(objects) == 0 && len(expressions) > 0 {
		return expressions[:1]
	}
	return objects
}

// deterministicSerial derives a stable `urn:uuid:` serial number (UUID v5 layout) from the document namespace.
func deterministicSerial(namespace string) string {
	sum := sha256.Sum256([]byte(namespace))
	b := sum[:16]
	b[6] = (b[6] & 0x0f) | 0x50
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
