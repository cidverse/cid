package sbommerge

import (
	"testing"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/sbom"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseOCIImage(t *testing.T) {
	// as recorded by gradle-build (tag inside the uri)
	image, ok := parseOCIImage("oci://ghcr.io/cidverse/jdk:21.0.10-patch.7@sha256:d25baaca79b1a76d0073563fd21823c3ac1cd67a43cb669697dc11b4bcf5a711", "ghcr.io/cidverse/jdk:21.0.10-patch.7")
	require.True(t, ok)
	assert.Equal(t, ociImage{repository: "ghcr.io/cidverse/jdk", tag: "21.0.10-patch.7", digest: "sha256:d25baaca79b1a76d0073563fd21823c3ac1cd67a43cb669697dc11b4bcf5a711"}, image)
	assert.Equal(t, "jdk", image.name())
	assert.Equal(t, "pkg:oci/jdk@sha256%3Ad25baaca79b1a76d0073563fd21823c3ac1cd67a43cb669697dc11b4bcf5a711?repository_url=ghcr.io/cidverse/jdk&tag=21.0.10-patch.7", image.purl())

	// tag from the human readable reference, registry port is no tag
	image, ok = parseOCIImage("oci://registry:5000/Team/App@sha256:def", "registry:5000/Team/App:1.2")
	require.True(t, ok)
	assert.Equal(t, "pkg:oci/app@sha256%3Adef?repository_url=registry:5000/Team/App&tag=1.2", image.purl())

	for _, uri := range []string{"", "oci://", "oci://ghcr.io/example/app:1", "nix-store://nix/store/abc-go", "oci://@sha256:abc"} {
		_, ok = parseOCIImage(uri, "")
		assert.False(t, ok, uri)
	}
}

func TestBuildTools(t *testing.T) {
	tools := buildTools([]actionsdk.ExecutedTool{
		{Step: "build", Type: "command", Name: "java", Version: "21.0.5", URI: "oci://ghcr.io/example/temurin@sha256:abc", Reference: "ghcr.io/example/temurin:21"},
		// the same image in another step: one tool
		{Step: "syft", Type: "command", Name: "javac", Version: "21.0.5", URI: "oci://ghcr.io/example/temurin@sha256:abc", Reference: "ghcr.io/example/temurin:21"},
		// executable on the host: name, version and content digest
		{Step: "build", Type: "command", Name: "git", Version: "2.47.0", Digest: "sha256:9a7"},
		// nix: the store path is kept in the comment
		{Step: "build", Type: "command", Name: "go", Version: "1.24.1", URI: "nix-store://nix/store/abc-go-1.24.1/bin/go"},
		{Step: "scan", Type: "action", Name: "cidverse/actions/gitleaks", Version: "1.0.0", URI: "oci://ghcr.io/cidverse/gitleaks@sha256:fff"},
	}, "0.14.0", "c1d")

	require.Len(t, tools, 5)
	assert.Equal(t, sbom.BuildTool{Name: "cid", Version: "0.14.0", PURL: "pkg:github/cidverse/cid@v0.14.0", Hashes: []sbom.Hash{{Alg: "SHA-256", Value: "c1d"}},
		Supplier: "cidverse", SupplierType: sbom.SupplierAgent, SupplierURL: "https://github.com/cidverse", Comment: "ran every cid step (builtin actions are part of cid)"}, tools[0])
	assert.Equal(t, sbom.BuildTool{Name: "temurin", Version: "21.0.5", PURL: "pkg:oci/temurin@sha256%3Aabc?repository_url=ghcr.io/example/temurin&tag=21",
		Hashes: []sbom.Hash{{Alg: "SHA-256", Value: "abc"}}, Supplier: "ghcr.io/example", SupplierType: sbom.SupplierAgent, Comment: "ran in cid step(s): build, syft"}, tools[1])
	assert.Equal(t, sbom.BuildTool{Name: "git", Version: "2.47.0", Hashes: []sbom.Hash{{Alg: "SHA-256", Value: "9a7"}}, Comment: "ran in cid step(s): build"}, tools[2])
	assert.Equal(t, sbom.BuildTool{Name: "go", Version: "1.24.1", Comment: "ran in cid step(s): build; from nix-store://nix/store/abc-go-1.24.1/bin/go"}, tools[3])
	assert.Equal(t, "gitleaks", tools[4].Name)
	assert.Equal(t, "1.0.0", tools[4].Version)
	assert.Equal(t, "pkg:oci/gitleaks@sha256%3Afff?repository_url=ghcr.io/cidverse/gitleaks", tools[4].PURL)
}
