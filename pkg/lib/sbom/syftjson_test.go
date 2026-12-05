package sbom

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// syftJSON is an excerpt of syft's native format (syft 1.52) for a GitHub Actions scan.
const syftJSON = `{
  "artifacts": [
    {"name": "actions/checkout", "version": "v7.0.1", "type": "github-action", "foundBy": "github-actions-usage-cataloger",
     "purl": "pkg:github/actions/checkout@v7.0.1", "metadataType": "github-actions-use-statement",
     "metadata": {"value": "actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1", "comment": "v7.0.1"}},
    {"name": "actions/checkout", "version": "v7.0.1", "type": "github-action", "foundBy": "github-actions-usage-cataloger",
     "purl": "pkg:github/actions/checkout@v7.0.1", "metadataType": "github-actions-use-statement",
     "metadata": {"value": "actions/checkout@3D3C42E5AAC5BA805825DA76410C181273BA90B1", "comment": "v7.0.1"}},
    {"name": "org/workflows/.github/workflows/build.yml", "version": "v1", "type": "github-action-workflow",
     "purl": "pkg:github/org/workflows@v1", "metadataType": "github-actions-use-statement",
     "metadata": {"value": "org/workflows/.github/workflows/build.yml@1111111111111111111111111111111111111111111111111111111111111111", "comment": "v1"}},
    {"name": "actions/setup-go", "version": "v5", "type": "github-action", "purl": "pkg:github/actions/setup-go@v5",
     "metadataType": "github-actions-use-statement", "metadata": {"value": "actions/setup-go@v5"}},
    {"name": "slf4j-api", "version": "2.0.20", "type": "java-archive", "purl": "pkg:maven/org.slf4j/slf4j-api@2.0.20",
     "metadataType": "java-archive", "metadata": {"virtualPath": "/libs/slf4j-api.jar"}}
  ],
  "descriptor": {"name": "syft", "version": "1.52.0"},
  "schema": {"version": "16.1.0"}
}`

func TestSyftPinnedCommits(t *testing.T) {
	commits, err := SyftPinnedCommits([]byte(syftJSON))
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{
		// once per commit, case-insensitive
		"pkg:github/actions/checkout@v7.0.1": {"3d3c42e5aac5ba805825da76410c181273ba90b1"},
		// reusable workflow with path, sha256 repository
		"pkg:github/org/workflows@v1": {"1111111111111111111111111111111111111111111111111111111111111111"},
		// setup-go is pinned to a tag, not a commit: left out
	}, commits)

	_, err = SyftPinnedCommits([]byte("not json"))
	assert.Error(t, err)
}

func TestMergeCycloneDXPinnedCommits(t *testing.T) {
	commits, err := SyftPinnedCommits([]byte(syftJSON))
	require.NoError(t, err)
	doc, err := MergeCycloneDX(MergeOptions{Name: "app", PinnedCommits: commits}, []Input{
		cdxInput("syft.cdx.json", `{"bomFormat": "CycloneDX", "metadata": {"tools": {"components": [{"name": "syft"}]}},
			"components": [
				{"name": "actions/checkout", "version": "v7.0.1", "purl": "pkg:github/actions/checkout@v7.0.1",
					"properties": [{"name": "syft:package:type", "value": "github-action"}]},
				{"name": "org/workflows", "version": "v1", "purl": "pkg:github/org/workflows@v1",
					"properties": [{"name": "syft:package:type", "value": "github-action-workflow"}]}
			]}`),
	})
	require.NoError(t, err)
	assert.Equal(t, []Hash{{Alg: "SHA-1", Value: "3d3c42e5aac5ba805825da76410c181273ba90b1", GitCommit: true}}, doc.Package("pkg:github/actions/checkout@v7.0.1").Hashes)
	assert.Equal(t, []Hash{{Alg: "SHA-256", Value: "1111111111111111111111111111111111111111111111111111111111111111", GitCommit: true}}, doc.Package("pkg:github/org/workflows@v1").Hashes)

	// SPDX: verifiedUsing with the commit, marked as such
	out, err := WriteSPDX3(doc, testWriteOptions)
	require.NoError(t, err)
	var parsed struct {
		Graph []map[string]any `json:"@graph"`
	}
	require.NoError(t, json.Unmarshal(out, &parsed))
	for _, n := range parsed.Graph {
		if n["spdxId"] == testWriteOptions.Namespace+"package/pkg:github%2Factions%2Fcheckout@v7.0.1" {
			assert.Equal(t, []any{map[string]any{"type": "Hash", "algorithm": "sha1", "hashValue": "3d3c42e5aac5ba805825da76410c181273ba90b1", "comment": "git commit the package is pinned to"}}, n["verifiedUsing"])
		}
	}

	// CycloneDX: a commit id is no content hash
	cdx, err := WriteCycloneDX(doc, testWriteOptions)
	require.NoError(t, err)
	assert.NotContains(t, string(cdx), "3d3c42e5")
}

func TestSyftJSONToCycloneDX(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("testdata", "syft.syft.json"))
	require.NoError(t, err)
	bom, err := SyftJSONToCycloneDX(content)
	require.NoError(t, err)

	// tool and subject (the scanned directory, no purl)
	assert.Equal(t, []CdxComponent{{Type: "application", Author: "anchore", Name: "syft", Version: "1.52.0"}}, bom.Metadata.Tools.Components)
	assert.Equal(t, &CdxComponent{Type: "file", BOMRef: "src-1", Name: "my-module", Version: "1.0.0"}, bom.Metadata.Component)

	components := map[string]CdxComponent{}
	for _, c := range bom.Components {
		components[c.BOMRef] = c
	}
	require.Len(t, components, 7) // 5 packages + 2 files with digests

	// the properties syft's CycloneDX encoder writes
	wrapper := components["a1b2c3d4"]
	assert.Equal(t, "cpe:2.3:a:gradle:gradle-wrapper:*:*:*:*:*:*:*:*", wrapper.CPE)
	assert.Equal(t, []CdxProperty{
		{Name: "syft:cpe23", Value: "cpe:2.3:a:gradle_wrapper:gradle_wrapper:*:*:*:*:*:*:*:*"},
		{Name: "syft:package:foundBy", Value: "java-archive-cataloger"},
		{Name: "syft:package:language", Value: "java"},
		{Name: "syft:package:type", Value: "java-archive"},
		{Name: "syft:package:metadataType", Value: "java-archive"},
		{Name: "syft:location:0:path", Value: "/gradle/wrapper/gradle-wrapper.jar"},
		{Name: "syft:metadata:virtualPath", Value: "/gradle/wrapper/gradle-wrapper.jar"},
	}, wrapper.Properties)
	assert.Equal(t, []CdxLicenseEntry{{License: &CdxLicense{ID: "Apache-2.0"}}}, wrapper.Licenses)

	// licenses: spdx id, spdx expression, free text; java archive digest, pom description / url
	slf4j := components["e5f6a7b8"]
	assert.Equal(t, []CdxLicenseEntry{
		{License: &CdxLicense{ID: "MIT", URL: "https://opensource.org/license/MIT"}},
		{Expression: "Apache-2.0 OR MIT"},
		{License: &CdxLicense{Name: "Some Custom License"}},
	}, slf4j.Licenses)
	assert.Equal(t, []CdxHash{{Alg: "SHA-1", Content: "AB12CD"}}, slf4j.Hashes)
	assert.Equal(t, "The slf4j API", slf4j.Description)
	assert.Equal(t, []CdxExternalReference{{Type: "website", URL: "http://www.slf4j.org"}}, slf4j.ExternalReferences)

	// other metadata shapes never fail the document, their digests aren't the package's
	assert.Empty(t, components["deadbeef"].Hashes)

	// files with digests, relative to the scanned directory
	assert.Equal(t, CdxComponent{Type: "file", BOMRef: "f-1111", Name: "gradle/wrapper/gradle-wrapper.jar", Hashes: []CdxHash{
		{Alg: "SHA-1", Content: "4f4ad32658d8704946d21f466aab413fe3f71012"},
		{Alg: "SHA-256", Content: "81a82aaea5abcc8ff68b3dfcb58b3c3c429378efd98e7433460610fecd7ae45f"},
	}}, components["f-1111"])
	assert.NotContains(t, components, "f-3333")

	// dependency-of only: slf4j is a dependency of app
	assert.Equal(t, []CdxDependency{{Ref: "c9d0e1f2", DependsOn: []string{"e5f6a7b8"}}}, bom.Dependencies)

	_, err = SyftJSONToCycloneDX([]byte(`{"descriptor": {"name": "other"}}`))
	assert.Error(t, err)
}

func TestMergeSyftJSON(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("testdata", "syft.syft.json"))
	require.NoError(t, err)
	doc, err := MergeCycloneDX(MergeOptions{Name: "my-module", BaseDir: "/builds/acme/my-module"}, []Input{
		{Name: "syft-my-module.syft.json", Format: FormatSyftJSON, Content: content},
	})
	require.NoError(t, err)
	require.Len(t, doc.Inputs, 1)
	assert.True(t, doc.Inputs[0].Scanner)
	assert.Equal(t, []string{"anchore/syft@1.52.0"}, doc.Inputs[0].Tools)

	// the action: build-time, pinned commit as hash, supplied by its owner
	checkout := doc.Package("pkg:github/actions/checkout@v7.0.1")
	require.NotNil(t, checkout)
	assert.Equal(t, LifecycleBuild, checkout.Lifecycle)
	assert.Equal(t, []Hash{{Alg: "SHA-1", Value: "3d3c42e5aac5ba805825da76410c181273ba90b1", GitCommit: true}}, checkout.Hashes)
	assert.Equal(t, "actions", checkout.Supplier)

	// the wrapper: build-time, hashes of the file it is
	wrapper := doc.Package("pkg:maven/gradle-wrapper/gradle-wrapper")
	require.NotNil(t, wrapper)
	assert.Equal(t, LifecycleBuild, wrapper.Lifecycle)
	assert.Equal(t, []Hash{
		{Alg: "SHA-1", Value: "4f4ad32658d8704946d21f466aab413fe3f71012"},
		{Alg: "SHA-256", Value: "81a82aaea5abcc8ff68b3dfcb58b3c3c429378efd98e7433460610fecd7ae45f"},
	}, wrapper.Hashes)

	// app.jar: the file's hash, slf4j inside it keeps its own archive digest (nested, not the file)
	assert.Equal(t, []Hash{{Alg: "SHA-256", Value: "00aa"}}, doc.Package("pkg:maven/com.example/app@1.0.0").Hashes)
	assert.Equal(t, []Hash{{Alg: "SHA-1", Value: "ab12cd"}}, doc.Package("pkg:maven/org.slf4j/slf4j-api@2.0.20").Hashes)
	assert.Equal(t, TechniqueBinaryAnalysis, doc.Package("pkg:maven/org.slf4j/slf4j-api@2.0.20").Sources[0].Technique)
}
