package sbom

import (
	"encoding/json"
	"fmt"
)

// CycloneDX JSON subset: only the fields the merge reads or the export writes. Unknown fields are ignored on import.

type CdxBOM struct {
	BOMFormat    string          `json:"bomFormat"`
	SpecVersion  string          `json:"specVersion"`
	SerialNumber string          `json:"serialNumber,omitempty"`
	Version      int             `json:"version,omitempty"`
	Metadata     *CdxMetadata    `json:"metadata,omitempty"`
	Components   []CdxComponent  `json:"components,omitempty"`
	Dependencies []CdxDependency `json:"dependencies,omitempty"`
}

type CdxMetadata struct {
	Timestamp  string        `json:"timestamp,omitempty"`
	Tools      *CdxTools     `json:"tools,omitempty"`
	Component  *CdxComponent `json:"component,omitempty"`
	Properties []CdxProperty `json:"properties,omitempty"`
}

// CdxTools accepts both the legacy array form (CycloneDX <= 1.4: `tools: [{vendor, name, version}]`) and the object
// form (CycloneDX >= 1.5: `tools: {components: [...], services: [...]}`); it always marshals the object form.
type CdxTools struct {
	Components []CdxComponent `json:"components,omitempty"`
	Services   []CdxComponent `json:"services,omitempty"`
}

func (t *CdxTools) UnmarshalJSON(data []byte) error {
	var legacy []struct {
		Vendor  string `json:"vendor"`
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &legacy); err == nil {
		for _, tool := range legacy {
			t.Components = append(t.Components, CdxComponent{Type: "application", Group: tool.Vendor, Name: tool.Name, Version: tool.Version})
		}
		return nil
	}

	type plain CdxTools
	var obj plain
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("unsupported cyclonedx tools format: %w", err)
	}
	*t = CdxTools(obj)
	return nil
}

type CdxComponent struct {
	Type               string                 `json:"type,omitempty"`
	BOMRef             string                 `json:"bom-ref,omitempty"`
	Supplier           *CdxOrganization       `json:"supplier,omitempty"`
	Author             string                 `json:"author,omitempty"`
	Publisher          string                 `json:"publisher,omitempty"`
	Group              string                 `json:"group,omitempty"`
	Name               string                 `json:"name"`
	Version            string                 `json:"version,omitempty"`
	Description        string                 `json:"description,omitempty"`
	Copyright          string                 `json:"copyright,omitempty"`
	Scope              string                 `json:"scope,omitempty"`
	Hashes             []CdxHash              `json:"hashes,omitempty"`
	Licenses           []CdxLicenseEntry      `json:"licenses,omitempty"`
	PURL               string                 `json:"purl,omitempty"`
	CPE                string                 `json:"cpe,omitempty"`
	ExternalReferences []CdxExternalReference `json:"externalReferences,omitempty"`
	Properties         []CdxProperty          `json:"properties,omitempty"`
	Components         []CdxComponent         `json:"components,omitempty"`
	Evidence           *CdxEvidence           `json:"evidence,omitempty"`
}

type CdxOrganization struct {
	Name string   `json:"name,omitempty"`
	URL  []string `json:"url,omitempty"`
}

type CdxExternalReference struct {
	URL  string `json:"url"`
	Type string `json:"type"`
}

type CdxHash struct {
	Alg     string `json:"alg"`
	Content string `json:"content"`
}

type CdxLicenseEntry struct {
	License    *CdxLicense `json:"license,omitempty"`
	Expression string      `json:"expression,omitempty"`
	// Acknowledgement of an expression: `declared` or `concluded` (CycloneDX >= 1.6).
	Acknowledgement string `json:"acknowledgement,omitempty"`
}

type CdxLicense struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
	URL  string `json:"url,omitempty"`
	// Acknowledgement: `declared` or `concluded` (CycloneDX >= 1.6).
	Acknowledgement string `json:"acknowledgement,omitempty"`
}

type CdxProperty struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type CdxDependency struct {
	Ref       string   `json:"ref"`
	DependsOn []string `json:"dependsOn,omitempty"`
}

// CdxEvidence holds the component identity evidence; CycloneDX 1.5 has a single identity object, 1.6+ an array.
type CdxEvidence struct {
	Identity CdxIdentityList `json:"identity,omitempty"`
}

type CdxIdentityList []CdxIdentity

func (l *CdxIdentityList) UnmarshalJSON(data []byte) error {
	var list []CdxIdentity
	if err := json.Unmarshal(data, &list); err == nil {
		*l = list
		return nil
	}
	var single CdxIdentity
	if err := json.Unmarshal(data, &single); err != nil {
		return err
	}
	*l = []CdxIdentity{single}
	return nil
}

type CdxIdentity struct {
	Field      string      `json:"field"`
	Confidence *float64    `json:"confidence,omitempty"`
	Methods    []CdxMethod `json:"methods,omitempty"`
	Tools      []string    `json:"tools,omitempty"`
}

type CdxMethod struct {
	Technique  string   `json:"technique"`
	Confidence *float64 `json:"confidence,omitempty"` // required by the schema, nil if an input omits it
	Value      string   `json:"value,omitempty"`
}

// ParseCycloneDX parses a CycloneDX JSON document.
func ParseCycloneDX(content []byte) (*CdxBOM, error) {
	var bom CdxBOM
	if err := json.Unmarshal(content, &bom); err != nil {
		return nil, fmt.Errorf("failed to parse cyclonedx document: %w", err)
	}
	if bom.BOMFormat != "CycloneDX" {
		return nil, fmt.Errorf("not a cyclonedx document (bomFormat %q)", bom.BOMFormat)
	}
	return &bom, nil
}
