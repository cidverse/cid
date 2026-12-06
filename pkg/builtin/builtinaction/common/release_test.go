package common

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/go-rules/pkg/expr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReleaseAssetNames(t *testing.T) {
	names := ReleaseAssetNames([]*actionsdk.Artifact{
		{ArtifactID: "cli|binary|linux_amd64", Module: "cli", Name: "linux_amd64"},
		{ArtifactID: "server|binary|linux_amd64", Module: "server", Name: "linux_amd64"},
		{ArtifactID: "cli|binary|darwin_arm64", Module: "cli", Name: "darwin_arm64"},
	})

	assert.Equal(t, map[string]string{
		"cli|binary|linux_amd64":    "cli_linux_amd64",
		"server|binary|linux_amd64": "server_linux_amd64",
		"cli|binary|darwin_arm64":   "darwin_arm64",
	}, names)
}

func TestReleaseAssetNamesSingleModule(t *testing.T) {
	names := ReleaseAssetNames([]*actionsdk.Artifact{
		{ArtifactID: "cli|binary|linux_amd64", Module: "cli", Name: "linux_amd64"},
		{ArtifactID: "cli|binary|windows_amd64.exe", Module: "cli", Name: "windows_amd64.exe"},
	})

	assert.Equal(t, map[string]string{
		"cli|binary|linux_amd64":       "linux_amd64",
		"cli|binary|windows_amd64.exe": "windows_amd64.exe",
	}, names)
}

func TestReleaseFileNames(t *testing.T) {
	names := ReleaseFileNames([]*actionsdk.Artifact{
		{ArtifactID: "cli|binary|linux_amd64", Module: "cli", Name: "linux_amd64", Type: "binary"},
		{ArtifactID: "server|binary|linux_amd64", Module: "server", Name: "linux_amd64", Type: "binary"},
		{ArtifactID: "cli|binary|darwin_arm64", Module: "cli", Name: "darwin_arm64", Type: "binary"},
		{ArtifactID: "cli|attestation|linux_amd64.provenance.json", Module: "cli", Name: "linux_amd64.provenance.json", Type: "attestation", Format: "provenance"},
		{ArtifactID: "cli|attestation|darwin_arm64.provenance.json", Module: "cli", Name: "darwin_arm64.provenance.json", Type: "attestation", Format: "provenance"},
		{ArtifactID: "cli|attestation|orphan.provenance.json", Module: "cli", Name: "orphan.provenance.json", Type: "attestation", Format: "provenance"},
		{ArtifactID: "cli|signature|cli_linux_amd64.asc", Module: "cli", Name: "cli_linux_amd64.asc", Type: "signature", Format: "pgp"},
	})

	assert.Equal(t, map[string]string{
		"cli|binary|linux_amd64":                       "cli_linux_amd64",
		"server|binary|linux_amd64":                    "server_linux_amd64",
		"cli|binary|darwin_arm64":                      "darwin_arm64",
		"cli|attestation|linux_amd64.provenance.json":  "cli_linux_amd64.provenance.json",
		"cli|attestation|darwin_arm64.provenance.json": "darwin_arm64.provenance.json",
		"cli|attestation|orphan.provenance.json":       "orphan.provenance.json",
		"cli|signature|cli_linux_amd64.asc":            "cli_linux_amd64.asc",
	}, names)
}

func TestReleaseFileNamesSBOM(t *testing.T) {
	names := ReleaseFileNames([]*actionsdk.Artifact{
		{ArtifactID: "api|sbom|maven-target-bom.cdx.json", Module: "api", Name: "maven-target-bom.cdx.json", Type: "sbom", Format: "cyclonedx-json"},
		{ArtifactID: "web|sbom|maven-target-bom.cdx.json", Module: "web", Name: "maven-target-bom.cdx.json", Type: "sbom", Format: "cyclonedx-json"},
		{ArtifactID: "api|sbom|/tmp/syft-api.cdx.json", Module: "api", Name: "syft-api.cdx.json", Type: "sbom", Format: "cyclonedx-json"},
		{ArtifactID: "api|signature|api_maven-target-bom.cdx.json.asc", Module: "api", Name: "api_maven-target-bom.cdx.json.asc", Type: "signature", Format: "pgp"},
	})

	assert.Equal(t, map[string]string{
		"api|sbom|maven-target-bom.cdx.json":              "api_maven-target-bom.cdx.json",
		"web|sbom|maven-target-bom.cdx.json":              "web_maven-target-bom.cdx.json",
		"api|sbom|/tmp/syft-api.cdx.json":                 "syft-api.cdx.json",
		"api|signature|api_maven-target-bom.cdx.json.asc": "api_maven-target-bom.cdx.json.asc",
	}, names)
}

func TestBinaryArtifacts(t *testing.T) {
	binaries := BinaryArtifacts([]*actionsdk.Artifact{
		{ArtifactID: "a", Type: "binary"},
		{ArtifactID: "b", Type: "signature"},
		{ArtifactID: "c", Type: "checksum"},
	})

	require.Len(t, binaries, 1)
	assert.Equal(t, "a", binaries[0].ArtifactID)
}

func TestSHA256FileAndChecksumLine(t *testing.T) {
	file := filepath.Join(t.TempDir(), "linux_amd64")
	require.NoError(t, os.WriteFile(file, []byte("hello\n"), 0o600))

	digest, err := SHA256File(file)
	require.NoError(t, err)
	assert.Equal(t, "5891b5b522d5df086d0ff0b110fbd9d21bb4fc7163af34d08286a2e846f6be03", digest)
	assert.Equal(t, "5891b5b522d5df086d0ff0b110fbd9d21bb4fc7163af34d08286a2e846f6be03  linux_amd64\n", ChecksumLine(digest, "linux_amd64"))
}

func TestReleaseAssets(t *testing.T) {
	binary := &actionsdk.Artifact{ArtifactID: "cli|binary|app", Module: "cli", Name: "app", Type: "binary"}
	prov := &actionsdk.Artifact{ArtifactID: "cli|attestation|app.provenance.json", Module: "cli", Name: "app.provenance.json", Type: "attestation", Format: "provenance"}
	asc := &actionsdk.Artifact{ArtifactID: "cli|signature|app.asc", Module: "cli", Name: "app.asc", Type: "signature", Format: "pgp"}
	attestation := &actionsdk.Artifact{ArtifactID: "root|signature|" + ReleaseAttestationFileName, Module: "root", Name: ReleaseAttestationFileName, Type: "signature", Format: "sigstore"}

	// without the release attestation (e.g. gpg signing) the per-binary provenance is published
	assert.Equal(t, []*actionsdk.Artifact{binary, prov, asc}, ReleaseAssets([]*actionsdk.Artifact{binary, prov, asc}))

	// the release attestation replaces it
	input := []*actionsdk.Artifact{binary, prov, attestation}
	assert.Equal(t, []*actionsdk.Artifact{binary, attestation}, ReleaseAssets(input))
	assert.Len(t, input, 3, "input is not modified")
}

func TestReleaseFileNamesMavenBundles(t *testing.T) {
	a := &actionsdk.Artifact{ArtifactID: "a|maven-bundle|central-bundle.zip", Module: "a", Name: "central-bundle.zip", Type: ArtifactTypeMavenBundle}
	b := &actionsdk.Artifact{ArtifactID: "b|maven-bundle|central-bundle.zip", Module: "b", Name: "central-bundle.zip", Type: ArtifactTypeMavenBundle}
	lib := &actionsdk.Artifact{ArtifactID: "lib|maven-bundle|lib-1.0.0.bundle.zip", Module: "lib", Name: "lib-1.0.0.bundle.zip", Type: ArtifactTypeMavenBundle}

	assert.Equal(t, map[string]string{
		a.ArtifactID:   "a_central-bundle.zip",
		b.ArtifactID:   "b_central-bundle.zip",
		lib.ArtifactID: "lib-1.0.0.bundle.zip",
	}, ReleaseFileNames([]*actionsdk.Artifact{a, b, lib}))
}

// TestReleaseQueriesOnlyCIDSBOMs: of all SBOMs only the cid SBOMs (sbom-merge) are released, signed and attested, the
// tool SBOMs they were merged from stay CI artifacts. Evaluated like ArtifactListV1 does.
func TestReleaseQueriesOnlyCIDSBOMs(t *testing.T) {
	matches := func(query string, a actionsdk.Artifact) bool {
		ok, err := expr.EvalBooleanExpression(query, map[string]interface{}{
			"id":             a.ArtifactID,
			"module":         a.Module,
			"artifact_type":  a.Type,
			"name":           a.Name,
			"format":         a.Format,
			"format_version": a.FormatVersion,
		})
		require.NoError(t, err)
		return ok
	}

	released := []actionsdk.Artifact{
		{ArtifactID: "app|sbom|cid-app.spdx3.json", Module: "app", Name: "cid-app.spdx3.json", Type: "sbom", Format: "spdx-json", FormatVersion: "3.0.1"},
		{ArtifactID: "app|sbom|cid-app.cdx.json", Module: "app", Name: "cid-app.cdx.json", Type: "sbom", Format: "cyclonedx-json", FormatVersion: "1.6"},
		{ArtifactID: "app|binary|linux_amd64", Module: "app", Name: "linux_amd64", Type: "binary"},
	}
	internal := []actionsdk.Artifact{
		{ArtifactID: "app|sbom|syft-app.cdx.json", Module: "app", Name: "syft-app.cdx.json", Type: "sbom", Format: "cyclonedx-json", FormatVersion: "1.6"},
		{ArtifactID: "app|sbom|maven-target-bom.cdx.json", Module: "app", Name: "maven-target-bom.cdx.json", Type: "sbom", Format: "cyclonedx-json", FormatVersion: "1.6"},
		// the prefix applies to the file name only
		{ArtifactID: "cid-app|sbom|syft-cid-app.cdx.json", Module: "cid-app", Name: "syft-cid-app.cdx.json", Type: "sbom", Format: "cyclonedx-json"},
		{ArtifactID: "app|report|cid-report.json", Module: "app", Name: "cid-report.json", Type: "report"},
	}
	for _, query := range []string{ReleaseArtifactQuery, SignableArtifactQuery, SigstoreSubjectQuery} {
		for _, a := range released {
			assert.True(t, matches(query, a), "%s should match %s", a.ArtifactID, query)
		}
		for _, a := range internal {
			assert.False(t, matches(query, a), "%s should not match %s", a.ArtifactID, query)
		}
	}
}

// TestReleaseQueryMavenBundles: the signed maven bundle of a publish action is a release asset, the unsigned bundle of
// the build is not, neither is signed again (its files are, inside the bundle).
func TestReleaseQueryMavenBundles(t *testing.T) {
	matches := func(query string, a actionsdk.Artifact) bool {
		ok, err := expr.EvalBooleanExpression(query, map[string]interface{}{
			"id":             a.ArtifactID,
			"module":         a.Module,
			"artifact_type":  a.Type,
			"name":           a.Name,
			"format":         a.Format,
			"format_version": a.FormatVersion,
		})
		require.NoError(t, err)
		return ok
	}

	releaseBundle := actionsdk.Artifact{ArtifactID: "lib|maven-release-bundle|lib-1.0.0.release.bundle.zip", Module: "lib", Name: "lib-1.0.0.release.bundle.zip", Type: ArtifactTypeMavenReleaseBundle, Format: ArtifactFormatZip}
	bundle := actionsdk.Artifact{ArtifactID: "lib|maven-bundle|lib-1.0.0.bundle.zip", Module: "lib", Name: "lib-1.0.0.bundle.zip", Type: ArtifactTypeMavenBundle, Format: ArtifactFormatZip}

	assert.True(t, matches(ReleaseArtifactQuery, releaseBundle))
	assert.False(t, matches(SignableArtifactQuery, releaseBundle))
	assert.False(t, matches(SigstoreSubjectQuery, releaseBundle))
	assert.False(t, matches(ReleaseArtifactQuery, bundle))
}

func TestMavenReleaseBundleName(t *testing.T) {
	assert.Equal(t, "lib-1.0.0.release.bundle.zip", MavenReleaseBundleName("lib-1.0.0.bundle.zip"))
	assert.Equal(t, "central-bundle.release.zip", MavenReleaseBundleName("central-bundle.zip"))
}
