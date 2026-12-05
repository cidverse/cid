package sbom

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testWriteOptions = WriteOptions{
	Namespace:   "urn:cid:sbom:my-module:1.0.0:",
	Created:     time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC),
	ToolVersion: "0.13.2",
}

func TestWriteSPDX3(t *testing.T) {
	doc := mergeFixtures(t)
	out, err := WriteSPDX3(doc, testWriteOptions)
	require.NoError(t, err)

	var parsed struct {
		Context string           `json:"@context"`
		Graph   []map[string]any `json:"@graph"`
	}
	require.NoError(t, json.Unmarshal(out, &parsed))
	assert.Equal(t, SPDX3Context, parsed.Context)

	byID := map[string]map[string]any{}
	byType := map[string][]map[string]any{}
	for _, n := range parsed.Graph {
		if id, ok := n["spdxId"].(string); ok {
			byID[id] = n
		}
		if id, ok := n["@id"].(string); ok {
			byID[id] = n
		}
		byType[n["type"].(string)] = append(byType[n["type"].(string)], n)
	}
	ns := testWriteOptions.Namespace
	toolMaven := ns + "tool/org.cyclonedx%2Fcyclonedx-maven-plugin@2.9.1"
	toolSyft := ns + "tool/anchore%2Fsyft@1.46.0"
	toolCid := ns + "tool/cid"

	// tools
	assert.Len(t, byType["Tool"], 3)
	assert.Equal(t, "syft 1.46.0", byID[toolSyft]["name"])
	assert.Equal(t, "cid 0.13.2", byID[toolCid]["name"])

	// document structure
	require.Len(t, byType["SpdxDocument"], 1)
	require.Len(t, byType["software_Sbom"], 1)
	sbom := byType["software_Sbom"][0]
	assert.Equal(t, []any{ns + "package/root"}, sbom["rootElement"])
	assert.Equal(t, []any{"analyzed", "build"}, sbom["software_sbomType"])
	assert.Equal(t, []any{ns + "sbom/cid"}, byType["SpdxDocument"][0]["rootElement"])

	// every referenced element exists
	for _, id := range sbom["element"].([]any) {
		assert.Contains(t, byID, id.(string))
	}
	for _, n := range parsed.Graph {
		if ci, ok := n["creationInfo"].(string); ok {
			assert.Contains(t, byID, ci, "creationInfo of %v", n["spdxId"])
		}
	}

	// package found by both tools: createdUsing lists both tools and cid, one evidence extension per input
	slf4j := byID[ns+"package/pkg:maven%2Forg.slf4j%2Fslf4j-api@2.0.13"]
	require.NotNil(t, slf4j)
	assert.Equal(t, "software_Package", slf4j["type"])
	assert.Equal(t, "2.0.13", slf4j["software_packageVersion"])
	assert.Equal(t, "pkg:maven/org.slf4j/slf4j-api@2.0.13?type=jar", slf4j["software_packageUrl"])
	assert.Equal(t, "library", slf4j["software_primaryPurpose"])
	assert.Equal(t, []any{toolMaven, toolSyft, toolCid}, byID[slf4j["creationInfo"].(string)]["createdUsing"])
	assert.Equal(t, []any{map[string]any{"type": "Hash", "algorithm": "sha256", "hashValue": "e7c2a48e8515ba1f49fa637d57b4e2f590b3f5bcf81d6d1a5bb0d1d1c1e1f1a1"}}, slf4j["verifiedUsing"])
	assert.Equal(t, []any{
		map[string]any{"type": "ExternalIdentifier", "externalIdentifierType": "cpe23", "identifier": "cpe:2.3:a:slf4j:slf4j-api:2.0.13:*:*:*:*:*:*:*"},
		map[string]any{"type": "ExternalIdentifier", "externalIdentifierType": "packageUrl", "identifier": "pkg:maven/org.slf4j/slf4j-api@2.0.13"},
	}, slf4j["externalIdentifier"])

	// supplier as Organization
	assert.Equal(t, ns+"organization/QOS.ch", slf4j["suppliedBy"])
	assert.Equal(t, "Organization", byID[ns+"organization/QOS.ch"]["type"])
	assert.Equal(t, "QOS.ch", byID[ns+"organization/QOS.ch"]["name"])
	assert.Len(t, byType["Organization"], 2) // QOS.ch, JUnit

	extensions := slf4j["extension"].([]any)
	require.Len(t, extensions, 3) // evidence maven, evidence syft, cdx properties
	evidence := extensions[0].(map[string]any)
	assert.Equal(t, ExtensionSourceEvidence, evidence["type"])
	assert.Equal(t, ns+"input/maven.cdx.json", evidence[ExtensionNamespace+"input"])
	assert.Equal(t, []any{toolMaven}, evidence[ExtensionNamespace+"tool"])
	assert.Equal(t, "required", evidence[ExtensionNamespace+"scope"])
	assert.NotContains(t, evidence, ExtensionNamespace+"confidence") // not reported by the input, not made up
	evidence = extensions[1].(map[string]any)
	assert.Equal(t, []any{toolSyft}, evidence[ExtensionNamespace+"tool"])
	assert.Equal(t, "java-pom-cataloger", evidence[ExtensionNamespace+"detail"])
	props := extensions[2].(map[string]any)
	assert.Equal(t, "extension_CdxPropertiesExtension", props["type"])
	assert.Equal(t, []any{map[string]any{"type": "extension_CdxPropertyEntry", "extension_cdxPropName": "syft:package:foundBy", "extension_cdxPropValue": "java-pom-cataloger"}}, props["extension_cdxProperty"])

	// relationships: licenses keep their tools, edges are grouped per reporting input
	relationships := map[string][]map[string]any{}
	for _, r := range byType["Relationship"] {
		relationships[r["relationshipType"].(string)] = append(relationships[r["relationshipType"].(string)], r)
	}
	moduleID := ns + "package/root" // the maven project is the root
	var moduleLicense map[string]any
	for _, r := range relationships["hasDeclaredLicense"] {
		if r["from"] == moduleID {
			moduleLicense = r
		}
	}
	require.NotNil(t, moduleLicense)
	assert.Equal(t, []any{ns + "license/Apache-2.0"}, moduleLicense["to"])
	assert.Equal(t, []any{toolSyft, toolCid}, byID[moduleLicense["creationInfo"].(string)]["createdUsing"])
	assert.Equal(t, "Apache-2.0", byID[ns+"license/Apache-2.0"]["simplelicensing_licenseExpression"])
	// a license reference keeps the license url
	epl := byID[ns+"license/LicenseRef-Eclipse-Public-License-v2.0"]
	require.NotNil(t, epl)
	assert.Equal(t, []any{map[string]any{"type": "DictionaryEntry", "key": "LicenseRef-Eclipse-Public-License-v2.0", "value": "https://www.eclipse.org/legal/epl-v20.html"}}, epl["simplelicensing_customIdToUri"])
	// concrete licenses for root, junit, slf4j; explicit NOASSERTION for everything no input states a license for
	// (file, guava, npm asset, the two input documents)
	concrete, noAssertion := 0, map[string]bool{}
	for _, r := range relationships["hasDeclaredLicense"] {
		if r["to"].([]any)[0] == NoAssertionLicense {
			noAssertion[r["from"].(string)] = true
		} else {
			concrete++
		}
	}
	assert.Equal(t, 3, concrete)
	assert.Equal(t, map[string]bool{
		ns + "file/.github%2Fworkflows%2Fci.yml":                       true,
		ns + "package/pkg:maven%2Fcom.google.guava%2Fguava@33.0.0-jre": true,
		ns + "package/pkg:npm%2F@scope%2Fweb-asset@1.2.3":              true,
		ns + "input/maven.cdx.json":                                    true,
		ns + "input/syft.cdx.json":                                     true,
	}, noAssertion)
	assert.Empty(t, relationships["hasConcludedLicense"])

	require.Len(t, relationships["dependsOn"], 1)
	var moduleDeps map[string]any
	for _, r := range relationships["dependsOn"] {
		if r["from"] == moduleID {
			moduleDeps = r
		}
	}
	require.NotNil(t, moduleDeps)
	assert.Len(t, moduleDeps["to"], 2)
	assert.Equal(t, []any{toolMaven, toolCid}, byID[moduleDeps["creationInfo"].(string)]["createdUsing"])
	// contains: packages without relationship (inferred, no assertion)
	require.Len(t, relationships["contains"], 1)
	inferred := relationships["contains"][0]
	assert.Equal(t, []any{
		ns + "package/pkg:maven%2Fcom.google.guava%2Fguava@33.0.0-jre",
		ns + "package/pkg:npm%2F@scope%2Fweb-asset@1.2.3",
	}, inferred["to"])
	// the workflow file is build-time: a lifecycle scoped relationship
	require.Len(t, byType["LifecycleScopedRelationship"], 1)
	workflow := byType["LifecycleScopedRelationship"][0]
	assert.Equal(t, "contains", workflow["relationshipType"])
	assert.Equal(t, "build", workflow["scope"])
	assert.Equal(t, []any{ns + "file/.github%2Fworkflows%2Fci.yml"}, workflow["to"])
	assert.Equal(t, "noAssertion", workflow["completeness"])
	assert.Equal(t, "noAssertion", inferred["completeness"])
	assert.Equal(t, []any{toolSyft, toolCid}, byID[inferred["creationInfo"].(string)]["createdUsing"])

	// root: the module with the maven project's identity
	root := byID[moduleID]
	assert.Equal(t, "software_Package", root["type"])
	assert.Equal(t, "my-module", root["name"])
	assert.Equal(t, "pkg:maven/com.example/my-module@1.0.0?type=jar", root["software_packageUrl"])
	assert.Equal(t, "application", root["software_primaryPurpose"])
	assert.Equal(t, []any{toolMaven, toolSyft, toolCid}, byID[root["creationInfo"].(string)]["createdUsing"])

	// syft's file component: a software_File with a module-relative path, no package properties
	file := byID[ns+"file/.github%2Fworkflows%2Fci.yml"]
	require.NotNil(t, file)
	assert.Equal(t, "software_File", file["type"])
	assert.Equal(t, ".github/workflows/ci.yml", file["name"])
	assert.Equal(t, "file", file["software_fileKind"])
	assert.NotContains(t, file, "software_packageUrl")
	assert.NotContains(t, string(out), "/builds/acme")

	// copyright: from the input, NOASSERTION where no input states one
	assert.Equal(t, "Copyright (c) 2004-2024 QOS.ch", slf4j["software_copyrightText"])
	assert.Equal(t, NoAssertion, root["software_copyrightText"])
	assert.Equal(t, NoAssertion, file["software_copyrightText"])
	assert.Equal(t, NoAssertion, byID[ns+"input/syft.cdx.json"]["software_copyrightText"])
	assert.Contains(t, byType["SpdxDocument"][0]["profileConformance"], "expandedLicensing")

	// description and external references
	assert.Equal(t, "The slf4j API", slf4j["description"])
	assert.Equal(t, "http://www.slf4j.org", slf4j["software_homePage"])
	assert.Equal(t, []any{
		map[string]any{"type": "ExternalRef", "externalRefType": "altWebPage", "locator": []any{"http://www.slf4j.org"}},
		map[string]any{"type": "ExternalRef", "externalRefType": "vcs", "locator": []any{"https://github.com/qos-ch/slf4j"}},
		map[string]any{"type": "ExternalRef", "externalRefType": "other", "locator": []any{"https://example.com/slf4j.cdx.json"}, "comment": "cyclonedx externalReference type: bom"},
	}, slf4j["externalRef"])

	// merge recorded as build with both inputs
	require.Len(t, byType["build_Build"], 1)
	assert.Equal(t, MergeBuildType, byType["build_Build"][0]["build_buildType"])
	require.Len(t, relationships["hasInput"], 1)
	assert.Equal(t, []any{ns + "input/maven.cdx.json", ns + "input/syft.cdx.json"}, relationships["hasInput"][0]["to"])
	input := byID[ns+"input/syft.cdx.json"]
	assert.Equal(t, "bom", input["software_primaryPurpose"])
	assert.Equal(t, []any{map[string]any{"type": "Hash", "algorithm": "sha256", "hashValue": "sha-syft.cdx.json"}}, input["verifiedUsing"])
	assert.Equal(t, []any{toolSyft, toolCid}, byID[input["creationInfo"].(string)]["createdUsing"])

	// creation info
	base := byID["_:creationinfo-0"]
	assert.Equal(t, SPDX3Version, base["specVersion"])
	assert.Equal(t, "2026-12-05T12:00:00Z", base["created"])
	assert.Equal(t, []any{ns + "agent/cid"}, base["createdBy"])

	// deterministic
	again, err := WriteSPDX3(mergeFixtures(t), testWriteOptions)
	require.NoError(t, err)
	assert.Equal(t, string(out), string(again))
}

func TestWriteSPDX3RequiresNamespace(t *testing.T) {
	_, err := WriteSPDX3(mergeFixtures(t), WriteOptions{})
	assert.Error(t, err)
}

func TestWriteCycloneDX(t *testing.T) {
	doc := mergeFixtures(t)
	out, err := WriteCycloneDX(doc, testWriteOptions)
	require.NoError(t, err)

	bom, err := ParseCycloneDX(out)
	require.NoError(t, err)
	assert.Equal(t, CycloneDXVersion, bom.SpecVersion)
	assert.Regexp(t, `^urn:uuid:[0-9a-f]{8}-[0-9a-f]{4}-5[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, bom.SerialNumber)
	assert.Equal(t, "2026-12-05T12:00:00Z", bom.Metadata.Timestamp)

	// root and tools
	require.NotNil(t, bom.Metadata.Component)
	assert.Equal(t, "my-module", bom.Metadata.Component.Name)
	assert.Equal(t, "1.0.0", bom.Metadata.Component.Version)
	assert.Equal(t, "pkg:maven/com.example/my-module@1.0.0?type=jar", bom.Metadata.Component.PURL)
	assert.Equal(t, []CdxLicenseEntry{{License: &CdxLicense{ID: "Apache-2.0", Acknowledgement: "declared"}}}, bom.Metadata.Component.Licenses)
	require.Len(t, bom.Metadata.Tools.Components, 3)
	assert.Equal(t, "cid", bom.Metadata.Tools.Components[0].Name)

	components := map[string]CdxComponent{}
	for _, c := range bom.Components {
		components[c.BOMRef] = c
	}
	require.Len(t, components, 5)

	slf4j := components["pkg:maven/org.slf4j/slf4j-api@2.0.13"]
	assert.Equal(t, "required", slf4j.Scope)
	require.NotNil(t, slf4j.Evidence)
	require.Len(t, slf4j.Evidence.Identity, 2)
	assert.Equal(t, "purl", slf4j.Evidence.Identity[0].Field)
	assert.Equal(t, []string{"tool:org.cyclonedx/cyclonedx-maven-plugin@2.9.1"}, slf4j.Evidence.Identity[0].Tools)
	assert.Equal(t, []string{"tool:anchore/syft@1.46.0"}, slf4j.Evidence.Identity[1].Tools)
	assert.Empty(t, slf4j.Evidence.Identity[0].Methods) // a method requires a confidence, none was reported
	assert.Equal(t, []CdxLicenseEntry{{License: &CdxLicense{ID: "MIT", Acknowledgement: "declared"}}}, slf4j.Licenses)
	assert.Equal(t, "Copyright (c) 2004-2024 QOS.ch", slf4j.Copyright)
	assert.Equal(t, &CdxOrganization{Name: "QOS.ch"}, slf4j.Supplier)
	assert.Equal(t, "pkg:maven/org.slf4j/slf4j-api@2.0.13?type=jar", slf4j.PURL)
	assert.Equal(t, "cpe:2.3:a:slf4j:slf4j-api:2.0.13:*:*:*:*:*:*:*", slf4j.CPE)

	assert.Equal(t, "The slf4j API", slf4j.Description)
	assert.Equal(t, []CdxExternalReference{
		{URL: "http://www.slf4j.org", Type: "website"},
		{URL: "https://github.com/qos-ch/slf4j", Type: "vcs"},
		{URL: "https://example.com/slf4j.cdx.json", Type: "bom"},
	}, slf4j.ExternalReferences)

	file := components["file:.github/workflows/ci.yml"]
	assert.Equal(t, "file", file.Type)
	assert.Equal(t, ".github/workflows/ci.yml", file.Name)

	junit := components["pkg:maven/org.junit.jupiter/junit-jupiter-api@5.10.2"]
	assert.Equal(t, []CdxLicenseEntry{{License: &CdxLicense{Name: "Eclipse Public License v2.0", URL: "https://www.eclipse.org/legal/epl-v20.html", Acknowledgement: "declared"}}}, junit.Licenses)
	assert.Empty(t, junit.Copyright) // no NOASSERTION placeholder in CycloneDX

	// the root's dependencies, inferred contains edges are left out
	require.Len(t, bom.Dependencies, 1)
	assert.Equal(t, CdxDependency{Ref: RootKey, DependsOn: []string{
		"pkg:maven/org.junit.jupiter/junit-jupiter-api@5.10.2",
		"pkg:maven/org.slf4j/slf4j-api@2.0.13",
	}}, bom.Dependencies[0])

	// only fields defined by CycloneDX: no properties anywhere, the SPDX 3 document carries the rest
	assert.NotContains(t, string(out), `"properties"`)
	assert.NotContains(t, string(out), `cid:sbom:`)
}

func TestCdxLicensesMixed(t *testing.T) {
	// objects and an expression can't be combined: license ids / names win
	assert.Equal(t, []CdxLicenseEntry{{License: &CdxLicense{ID: "MIT", Acknowledgement: "declared"}}}, cdxLicenses([]*License{
		{Kind: "expression", Value: "MIT OR Apache-2.0"},
		{Kind: "id", Value: "MIT"},
	}))
	// expressions only: the first one
	assert.Equal(t, []CdxLicenseEntry{{Expression: "MIT OR Apache-2.0", Acknowledgement: "concluded"}}, cdxLicenses([]*License{
		{Kind: "expression", Value: "MIT OR Apache-2.0", Concluded: true},
		{Kind: "expression", Value: "BSD-3-Clause"},
	}))
	assert.Empty(t, cdxLicenses(nil))
}

func TestWriteConfidenceFromInput(t *testing.T) {
	doc, err := MergeCycloneDX(MergeOptions{Name: "x"}, []Input{cdxInput("other.cdx.json", `{"bomFormat": "CycloneDX",
		"components": [{"name": "lib", "purl": "pkg:npm/lib@1.0",
			"evidence": {"identity": [{"field": "purl", "methods": [{"technique": "hash-comparison", "confidence": 0.5}]}]}}]}`)})
	require.NoError(t, err)

	spdx, err := WriteSPDX3(doc, testWriteOptions)
	require.NoError(t, err)
	assert.Contains(t, string(spdx), `"`+ExtensionNamespace+`confidence": 0.5`)

	out, err := WriteCycloneDX(doc, testWriteOptions)
	require.NoError(t, err)
	bom, err := ParseCycloneDX(out)
	require.NoError(t, err)
	methods := bom.Components[0].Evidence.Identity[0].Methods
	require.Len(t, methods, 1)
	assert.Equal(t, "hash-comparison", methods[0].Technique)
	require.NotNil(t, methods[0].Confidence)
	assert.Equal(t, 0.5, *methods[0].Confidence)
}

func TestWriteSPDX3DistributionArtifacts(t *testing.T) {
	doc := mergeFixtures(t)
	doc.Artifacts = []DistributionArtifact{
		{Name: "central-bundle.zip", SHA256: "b1", Type: ArtifactTypeMavenBundle, Format: "zip"},
		{Name: "com/example/my-module/1.0.0/my-module-1.0.0.jar", SHA256: "e1", Bundle: "central-bundle.zip"},
		{Name: "com/example/my-module/1.0.0/my-module-1.0.0.pom", SHA256: "e2", Bundle: "central-bundle.zip"},
		{Name: "linux_amd64", SHA256: "a1", Type: "binary"},
		{Name: "my-module_app.jar", SHA256: "j1", Type: "binary", Format: "jar"},
	}
	out, err := WriteSPDX3(doc, testWriteOptions)
	require.NoError(t, err)

	var parsed struct {
		Graph []map[string]any `json:"@graph"`
	}
	require.NoError(t, json.Unmarshal(out, &parsed))
	ns := testWriteOptions.Namespace
	byID := map[string]map[string]any{}
	var distribution, bundleContains map[string]any
	for _, n := range parsed.Graph {
		if id, ok := n["spdxId"].(string); ok {
			byID[id] = n
		}
		if n["relationshipType"] == "hasDistributionArtifact" {
			distribution = n
		}
		if n["relationshipType"] == "contains" && n["from"] == ns+"artifact/central-bundle.zip" {
			bundleContains = n
		}
	}

	// every released file is a distribution artifact of the root, with its digest
	require.NotNil(t, distribution)
	assert.Equal(t, ns+"package/root", distribution["from"])
	assert.Len(t, distribution["to"], 5)
	jar := byID[ns+"artifact/com%2Fexample%2Fmy-module%2F1.0.0%2Fmy-module-1.0.0.jar"]
	require.NotNil(t, jar)
	assert.Equal(t, "software_File", jar["type"])
	assert.Equal(t, "archive", jar["software_primaryPurpose"])
	assert.Equal(t, []any{map[string]any{"type": "Hash", "algorithm": "sha256", "hashValue": "e1"}}, jar["verifiedUsing"])
	assert.Equal(t, "executable", byID[ns+"artifact/linux_amd64"]["software_primaryPurpose"])
	assert.Equal(t, "archive", byID[ns+"artifact/my-module_app.jar"]["software_primaryPurpose"])
	assert.Equal(t, "manifest", byID[ns+"artifact/com%2Fexample%2Fmy-module%2F1.0.0%2Fmy-module-1.0.0.pom"]["software_primaryPurpose"])

	// the bundle contains its files
	require.NotNil(t, bundleContains)
	assert.Len(t, bundleContains["to"], 2)

	// released files: the module's declared license (Apache-2.0, from syft), NOASSERTION copyright
	var linuxLicense map[string]any
	for _, n := range parsed.Graph {
		if n["relationshipType"] == "hasDeclaredLicense" && n["from"] == ns+"artifact/linux_amd64" {
			linuxLicense = n
		}
	}
	require.NotNil(t, linuxLicense)
	assert.Equal(t, []any{ns + "license/Apache-2.0"}, linuxLicense["to"])
	assert.Equal(t, "declared license of the released module", linuxLicense["comment"])
	assert.Equal(t, NoAssertion, byID[ns+"artifact/linux_amd64"]["software_copyrightText"])

	// listed in the sbom
	for _, n := range parsed.Graph {
		if n["type"] == "software_Sbom" {
			assert.Contains(t, n["element"], ns+"artifact/linux_amd64")
		}
	}

	// SPDX only: CycloneDX has no standard field for distribution artifacts without url
	cdx, err := WriteCycloneDX(doc, testWriteOptions)
	require.NoError(t, err)
	assert.NotContains(t, string(cdx), "linux_amd64")
}

func TestWriteSPDX3ConcludedAndRootLicenses(t *testing.T) {
	doc, err := MergeCycloneDX(MergeOptions{
		Name: "x",
		RootLicenses: []License{
			{Kind: "name", Value: "MIT Licence", URL: "https://example.com/LICENSE", Comment: "declared in the published pom", Inputs: []int{7}},
		},
	}, []Input{cdxInput("other.cdx.json", `{"bomFormat": "CycloneDX", "components": [{"name": "lib", "purl": "pkg:npm/lib@1.0",
		"licenses": [{"license": {"id": "MIT", "acknowledgement": "concluded"}}]}]}`)})
	require.NoError(t, err)

	// root license from the published metadata: no input, the comment as source
	root := doc.Package(RootKey)
	require.Len(t, root.Licenses, 1)
	assert.Empty(t, root.Licenses[0].Inputs)
	// concluded license kept as concluded
	lib := doc.Package("pkg:npm/lib@1.0")
	require.Len(t, lib.Licenses, 1)
	assert.True(t, lib.Licenses[0].Concluded)

	out, err := WriteSPDX3(doc, testWriteOptions)
	require.NoError(t, err)
	var parsed struct {
		Graph []map[string]any `json:"@graph"`
	}
	require.NoError(t, json.Unmarshal(out, &parsed))
	ns := testWriteOptions.Namespace
	rels := map[string][]map[string]any{}
	for _, n := range parsed.Graph {
		if n["type"] == "Relationship" {
			rels[n["from"].(string)+" "+n["relationshipType"].(string)] = append(rels[n["from"].(string)+" "+n["relationshipType"].(string)], n)
		}
	}

	rootLicense := rels[ns+"package/root hasDeclaredLicense"]
	require.Len(t, rootLicense, 1)
	assert.Equal(t, []any{ns + "license/LicenseRef-MIT-Licence"}, rootLicense[0]["to"])
	assert.Equal(t, "declared in the published pom", rootLicense[0]["comment"])

	// concluded only: the concluded license plus NOASSERTION as declared license
	libID := ns + "package/pkg:npm%2Flib@1.0"
	require.Len(t, rels[libID+" hasConcludedLicense"], 1)
	assert.Equal(t, []any{ns + "license/MIT"}, rels[libID+" hasConcludedLicense"][0]["to"])
	require.Len(t, rels[libID+" hasDeclaredLicense"], 1)
	assert.Equal(t, []any{NoAssertionLicense}, rels[libID+" hasDeclaredLicense"][0]["to"])
}

func TestWriteBuildTimeAndSuppliers(t *testing.T) {
	doc, err := MergeCycloneDX(MergeOptions{Name: "app", RootSupplier: "Jane Doe", RootSupplierType: SupplierPerson, RootSupplierURL: "https://example.com/jane", RootCopyright: "Copyright (c) 2026 Jane Doe"}, []Input{
		cdxInput("syft.cdx.json", `{"bomFormat": "CycloneDX", "metadata": {"tools": {"components": [{"name": "syft"}]}},
			"components": [{"name": "actions/checkout", "version": "v4", "purl": "pkg:github/actions/checkout@v4",
				"properties": [{"name": "syft:package:type", "value": "github-action"}]}]}`),
	})
	require.NoError(t, err)
	doc.Artifacts = []DistributionArtifact{{Name: "app.jar", SHA256: "aa", Type: "binary", Format: "jar"}}

	out, err := WriteSPDX3(doc, testWriteOptions)
	require.NoError(t, err)
	var parsed struct {
		Graph []map[string]any `json:"@graph"`
	}
	require.NoError(t, json.Unmarshal(out, &parsed))
	ns := testWriteOptions.Namespace
	byID := map[string]map[string]any{}
	var usesTool map[string]any
	for _, n := range parsed.Graph {
		if id, ok := n["spdxId"].(string); ok {
			byID[id] = n
		}
		if n["relationshipType"] == "usesTool" {
			usesTool = n
		}
	}

	// the action: a build tool of the root, supplied by its owning account (agent: person or organization unknown)
	require.NotNil(t, usesTool)
	assert.Equal(t, "LifecycleScopedRelationship", usesTool["type"])
	assert.Equal(t, "build", usesTool["scope"])
	assert.Equal(t, []any{ns + "package/pkg:github%2Factions%2Fcheckout@v4"}, usesTool["to"])
	action := byID[ns+"package/pkg:github%2Factions%2Fcheckout@v4"]
	assert.Equal(t, ns+"supplier/actions", action["suppliedBy"])
	assert.Equal(t, "Agent", byID[ns+"supplier/actions"]["type"])

	// root and released files: supplier (person) and copyright from the module's own metadata
	root := byID[ns+"package/root"]
	assert.Equal(t, ns+"person/Jane%20Doe", root["suppliedBy"])
	assert.Equal(t, "Person", byID[ns+"person/Jane%20Doe"]["type"])
	assert.Equal(t, []any{map[string]any{"type": "ExternalRef", "externalRefType": "altWebPage", "locator": []any{"https://example.com/jane"}}}, byID[ns+"person/Jane%20Doe"]["externalRef"])
	assert.Equal(t, "Copyright (c) 2026 Jane Doe", root["software_copyrightText"])
	jar := byID[ns+"artifact/app.jar"]
	assert.Equal(t, ns+"person/Jane%20Doe", jar["suppliedBy"])
	assert.Equal(t, "Copyright (c) 2026 Jane Doe", jar["software_copyrightText"])

	// CycloneDX: build tooling is excluded from the runtime
	cdx, err := WriteCycloneDX(doc, testWriteOptions)
	require.NoError(t, err)
	bom, err := ParseCycloneDX(cdx)
	require.NoError(t, err)
	require.Len(t, bom.Components, 1)
	assert.Equal(t, "excluded", bom.Components[0].Scope)
	assert.Equal(t, &CdxOrganization{Name: "actions"}, bom.Components[0].Supplier)
}
