package sbommerge

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/maven/mavencommon"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/sbom"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const listQuery = `artifact_type == "sbom" && module == "my-module"`

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "lib", "sbom", "testdata", name))
	require.NoError(t, err)
	return content
}

func TestSBOMMerge(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(mavencommon.MavenTestData(map[string]string{
		"NCI_PROJECT_PATH":   "cidverse-owner/cidverse-name",
		"NCI_REPOSITORY_URL": "https://gitlab.com/cidverse-owner/cidverse-name",
		// creation time is the commit time (reproducible)
		"NCI_COMMIT_TIMESTAMP": "2026-12-01T08:30:00Z",
	}, false), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: listQuery}).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|sbom|maven-target-bom.cdx.json", Module: "my-module", Name: "maven-target-bom.cdx.json", Type: "sbom", Format: "cyclonedx-json", FormatVersion: "1.6"},
		{ArtifactID: "my-module|sbom|syft-my-module.cdx.json", Module: "my-module", Name: "syft-my-module.cdx.json", Type: "sbom", Format: "cyclonedx-json", FormatVersion: "1.6"},
		// same syft output in other serializations: skipped
		{ArtifactID: "my-module|sbom|syft-my-module.spdx3.json", Module: "my-module", Name: "syft-my-module.spdx3.json", Type: "sbom", Format: "spdx-json", FormatVersion: "3.0.1"},
		// an earlier merge result is never merged again
		{ArtifactID: "my-module|sbom|cid-my-module.cdx.json", Module: "my-module", Name: "cid-my-module.cdx.json", Type: "sbom", Format: "cyclonedx-json", FormatVersion: "1.6"},
	}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|sbom|maven-target-bom.cdx.json"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{Bytes: fixture(t, "maven.cdx.json")}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|sbom|syft-my-module.cdx.json"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{Bytes: fixture(t, "syft.cdx.json")}, nil)

	// subjects: the module's binaries / bundles, named like the release (app.jar exists in two modules: prefixed)
	bundle := testBundle(t, map[string]string{
		"com/example/my-module/1.0.0/my-module-1.0.0.jar":     "jar-content",
		"com/example/my-module/1.0.0/my-module-1.0.0.jar.asc": "signature, skipped",
		"com/example/my-module/1.0.0/my-module-1.0.0.pom": `<project xmlns="http://maven.apache.org/POM/4.0.0"><licenses>
			<license><name>MIT Licence</name><url>https://example.com/LICENSE</url></license></licenses>
			<developers><developer><name>Jane Doe</name></developer></developers></project>`,
	})
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: DistributionArtifactQuery}).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|binary|app.jar", Module: "my-module", Name: "app.jar", Type: "binary", Format: "jar", SHA256: "aaaa"},
		{ArtifactID: "other|binary|app.jar", Module: "other", Name: "app.jar", Type: "binary", Format: "jar", SHA256: "bbbb"},
		{ArtifactID: "my-module|maven-bundle|central-bundle.zip", Module: "my-module", Name: "central-bundle.zip", Type: "maven-bundle", Format: "zip"},
	}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|maven-bundle|central-bundle.zip"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{Bytes: bundle}, nil)

	// copyright from the module's license file
	sdk.On("FileExistsV1", "/my-project/LICENSE").Return(true)
	sdk.On("FileReadV1", "/my-project/LICENSE").Return("MIT License\n\nCopyright (c) 2026 Jane Doe\n\nPermission is hereby granted ... the above copyright notice ...\n", nil)

	uploads := map[string]actionsdk.ArtifactUploadRequest{}
	sdk.On("ArtifactUploadV1", mock.Anything).Run(func(args mock.Arguments) {
		req := args.Get(0).(actionsdk.ArtifactUploadRequest)
		uploads[req.File] = req
	}).Return("", "", nil)

	action := Action{Sdk: sdk}
	require.NoError(t, action.Execute())

	require.Len(t, uploads, 2)
	spdx, ok := uploads["cid-my-module.spdx3.json"]
	require.True(t, ok)
	assert.Equal(t, "my-module", spdx.Module)
	assert.Equal(t, "sbom", spdx.Type)
	assert.Equal(t, "spdx-json", spdx.Format)
	assert.Equal(t, "3.0.1", spdx.FormatVersion)
	format, version, ok := common.DetectSBOMFormat(spdx.ContentBytes)
	assert.True(t, ok)
	assert.Equal(t, "spdx-json", format)
	assert.Equal(t, "3.0.1", version)
	assert.Contains(t, string(spdx.ContentBytes), `"urn:cid:sbom:cidverse-owner%2Fcidverse-name:my-module:1.0.0:package/root"`)
	assert.Contains(t, string(spdx.ContentBytes), `"created": "2026-12-01T08:30:00Z"`)
	content := string(spdx.ContentBytes)
	assert.Contains(t, content, `"hasDistributionArtifact"`)
	assert.Contains(t, content, `"name": "my-module_app.jar"`)
	assert.NotContains(t, content, `"hashValue": "bbbb"`) // other module
	assert.Contains(t, content, `"name": "central-bundle.zip"`)
	bundleSum := sha256.Sum256(bundle)
	assert.Contains(t, content, `"hashValue": "`+hex.EncodeToString(bundleSum[:])+`"`) // no recorded digest: hashed
	jarSum := sha256.Sum256([]byte("jar-content"))
	assert.Contains(t, content, `"name": "com/example/my-module/1.0.0/my-module-1.0.0.jar"`)
	assert.Contains(t, content, `"hashValue": "`+hex.EncodeToString(jarSum[:])+`"`)
	assert.NotContains(t, content, `.jar.asc`)
	// the root has the published coordinates and license of the bundle's pom
	assert.Contains(t, content, `"software_packageUrl": "pkg:maven/com.example/my-module@1.0.0"`)
	assert.Contains(t, content, `"simplelicensing_licenseExpression": "LicenseRef-MIT-Licence"`)
	assert.Contains(t, content, `"comment": "declared in the published pom"`)
	// supplier (the project, not the pom developer) and copyright (license file) of the module
	assert.Contains(t, content, `"suppliedBy": "urn:cid:sbom:cidverse-owner%2Fcidverse-name:my-module:1.0.0:supplier/cidverse-owner%2Fcidverse-name"`)
	assert.Contains(t, content, `"https://gitlab.com/cidverse-owner/cidverse-name"`)
	assert.NotContains(t, content, `"type": "Person"`)
	assert.Contains(t, content, `"software_copyrightText": "Copyright (c) 2026 Jane Doe"`)

	cdx, ok := uploads["cid-my-module.cdx.json"]
	require.True(t, ok)
	format, version, ok = common.DetectSBOMFormat(cdx.ContentBytes)
	assert.True(t, ok)
	assert.Equal(t, "cyclonedx-json", format)
	assert.Equal(t, "1.6", version)
	assert.Equal(t, "cyclonedx-json", cdx.Format)
	assert.Equal(t, "1.6", cdx.FormatVersion)
	assert.Contains(t, string(cdx.ContentBytes), `"timestamp": "2026-12-01T08:30:00Z"`)
}

func TestSBOMMergeCreationTime(t *testing.T) {
	now = func() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = time.Now })

	for name, tt := range map[string]struct {
		timestamp string
		want      time.Time
	}{
		"commit time":       {"2026-12-01T08:30:00Z", time.Date(2026, 12, 1, 8, 30, 0, 0, time.UTC)},
		"offset normalized": {"2026-12-01T09:30:00+01:00", time.Date(2026, 12, 1, 8, 30, 0, 0, time.UTC)},
		"missing: fallback": {"", time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)},
		"invalid: fallback": {"1764577800", time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)},
	} {
		t.Run(name, func(t *testing.T) {
			env := map[string]string{}
			if tt.timestamp != "" {
				env["NCI_COMMIT_TIMESTAMP"] = tt.timestamp
			}
			action := Action{Sdk: common.TestSetup(t)}
			got := action.creationTime(mavencommon.MavenTestData(env, false))
			assert.Equal(t, tt.want, got)
			assert.Equal(t, time.UTC, got.Location())
		})
	}
}

func testBundle(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, content := range files {
		f, err := w.Create(name)
		require.NoError(t, err)
		_, err = f.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return buf.Bytes()
}

func TestArtifactTypeMavenBundleInSync(t *testing.T) {
	assert.Equal(t, common.ArtifactTypeMavenBundle, sbom.ArtifactTypeMavenBundle)
}

func TestSBOMMergeNoInputs(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(mavencommon.MavenTestData(map[string]string{}, false), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: listQuery}).Return([]*actionsdk.Artifact{}, nil)

	action := Action{Sdk: sdk}
	require.NoError(t, action.Execute())
	sdk.AssertNotCalled(t, "ArtifactUploadV1", mock.Anything)
}

func TestSBOMMergeConflictFails(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(mavencommon.MavenTestData(map[string]string{}, false), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: listQuery}).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|sbom|a.cdx.json", Module: "my-module", Name: "a.cdx.json", Type: "sbom", Format: "cyclonedx-json"},
		{ArtifactID: "my-module|sbom|b.cdx.json", Module: "my-module", Name: "b.cdx.json", Type: "sbom", Format: "cyclonedx-json"},
	}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|sbom|a.cdx.json"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{
		Bytes: []byte(`{"bomFormat": "CycloneDX", "components": [{"name": "lib", "purl": "pkg:npm/lib@1.0", "hashes": [{"alg": "SHA-256", "content": "aaaa"}]}]}`),
	}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|sbom|b.cdx.json"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{
		Bytes: []byte(`{"bomFormat": "CycloneDX", "components": [{"name": "lib", "purl": "pkg:npm/lib@1.0", "hashes": [{"alg": "SHA-256", "content": "bbbb"}]}]}`),
	}, nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: DistributionArtifactQuery}).Return([]*actionsdk.Artifact{}, nil)
	sdk.On("FileExistsV1", mock.Anything).Return(false)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.ErrorContains(t, err, "pkg:npm/lib@1.0: conflicting hash")
	sdk.AssertNotCalled(t, "ArtifactUploadV1", mock.Anything)
}

func TestPublishedPURL(t *testing.T) {
	file := func(name string) sbom.DistributionArtifact {
		return sbom.DistributionArtifact{Name: name, Bundle: "bundle.zip"}
	}
	purl, pom := publishedPURL([]sbom.DistributionArtifact{
		{Name: "bundle.zip", Type: "maven-bundle"},
		file("io/github/cidverse/test/java-library-gradle/0.0.2/java-library-gradle-0.0.2.jar"),
		file("io/github/cidverse/test/java-library-gradle/0.0.2/java-library-gradle-0.0.2.pom"),
	})
	assert.Equal(t, "pkg:maven/io.github.cidverse.test/java-library-gradle@0.0.2", purl)
	assert.Equal(t, "io/github/cidverse/test/java-library-gradle/0.0.2/java-library-gradle-0.0.2.pom", pom)
	none := func(artifacts ...sbom.DistributionArtifact) {
		t.Helper()
		purl, pom := publishedPURL(artifacts)
		assert.Empty(t, purl)
		assert.Empty(t, pom)
	}
	// several artifacts in the bundle: no single coordinate
	none(file("org/example/a/1.0/a-1.0.pom"), file("org/example/b/1.0/b-1.0.pom"))
	// timestamped snapshot file name, a pom outside a bundle, no bundle
	none(file("org/example/a/1.0-SNAPSHOT/a-1.0-20261205.101500-1.pom"))
	none(sbom.DistributionArtifact{Name: "org/example/a/1.0/a-1.0.pom"})
	none()
}

func TestParsePOM(t *testing.T) {
	p := parsePOM([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <licenses>
    <license><name> MIT Licence </name><url>https://github.com/cidverse/test/blob/main/LICENSE</url></license>
    <license><url>https://www.apache.org/licenses/LICENSE-2.0</url></license>
    <license><distribution>repo</distribution></license>
  </licenses>
  <developers><developer><id>jd</id><name>Jane Doe</name></developer></developers>
  <dependencies>
    <dependency><groupId>org.slf4j</groupId><artifactId>slf4j-api</artifactId><version>2.0.20</version><scope>compile</scope></dependency>
    <dependency><groupId>org.example</groupId><artifactId>runtime-only</artifactId><scope>runtime</scope></dependency>
    <dependency><groupId>org.example</groupId><artifactId>no-scope</artifactId></dependency>
    <dependency><groupId>org.projectlombok</groupId><artifactId>lombok</artifactId><scope>provided</scope></dependency>
    <dependency><groupId>org.junit</groupId><artifactId>junit</artifactId><scope>test</scope>
      <licenses><license><name>not the project's</name></license></licenses></dependency>
  </dependencies>
</project>`))
	require.NotNil(t, p)
	assert.Equal(t, []sbom.License{
		{Kind: "name", Value: "MIT Licence", URL: "https://github.com/cidverse/test/blob/main/LICENSE", Comment: "declared in the published pom"},
		{Kind: "name", Value: "https://www.apache.org/licenses/LICENSE-2.0", URL: "https://www.apache.org/licenses/LICENSE-2.0", Comment: "declared in the published pom"},
	}, p.licenses())
	assert.Equal(t, []string{"pkg:maven/org.slf4j/slf4j-api", "pkg:maven/org.example/runtime-only", "pkg:maven/org.example/no-scope"}, p.runtimeDependencies())

	// no / invalid pom: unknown (nil), a pom without dependencies: none (empty)
	assert.Nil(t, parsePOM(nil))
	assert.Nil(t, parsePOM([]byte("not xml <")))
	var none *pom
	assert.Nil(t, none.runtimeDependencies())
	assert.Nil(t, none.licenses())
	assert.Equal(t, []string{}, parsePOM([]byte(`<project/>`)).runtimeDependencies())
}

func TestCopyright(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("FileExistsV1", "/m/LICENSE").Return(false)
	sdk.On("FileExistsV1", "/m/LICENSE.md").Return(true)
	sdk.On("FileReadV1", "/m/LICENSE.md").Return(`Apache License
   4. Redistribution. You must retain all copyright, patent, trademark notices
   Copyright [yyyy] [name of copyright owner]
Copyright 2019-2026 ACME Inc.
© 2024 Jane Doe
Copyright 2019-2026 ACME Inc.
`, nil)
	assert.Equal(t, "Copyright 2019-2026 ACME Inc.\n© 2024 Jane Doe", Action{Sdk: sdk}.copyright("/m"))
}

func TestSBOMMergeSupplierOverride(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(mavencommon.MavenTestData(map[string]string{"CID_SBOM_SUPPLIER": "ACME Inc."}, false), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: listQuery}).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|sbom|syft.cdx.json", Module: "my-module", Name: "syft.cdx.json", Type: "sbom", Format: "cyclonedx-json"},
	}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|sbom|syft.cdx.json"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{Bytes: fixture(t, "syft.cdx.json")}, nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: DistributionArtifactQuery}).Return([]*actionsdk.Artifact{}, nil)
	sdk.On("FileExistsV1", mock.Anything).Return(false)
	var spdx []byte
	sdk.On("ArtifactUploadV1", mock.Anything).Run(func(args mock.Arguments) {
		if req := args.Get(0).(actionsdk.ArtifactUploadRequest); req.Format == "spdx-json" {
			spdx = req.ContentBytes
		}
	}).Return("", "", nil)

	require.NoError(t, Action{Sdk: sdk}.Execute())
	assert.Contains(t, string(spdx), `"name": "ACME Inc."`)
	assert.Contains(t, string(spdx), `"type": "Organization"`)
}

func TestPrimaryArtifactHashes(t *testing.T) {
	pom := "com/example/lib/1.0/lib-1.0.pom"
	bundle := []sbom.DistributionArtifact{
		{Name: "bundle.zip", SHA256: "zz", Type: "maven-bundle"},
		{Name: "com/example/lib/1.0/lib-1.0-sources.jar", SHA256: "ss", Bundle: "bundle.zip"},
		{Name: "com/example/lib/1.0/lib-1.0.jar", SHA256: "jj", Bundle: "bundle.zip"},
		{Name: pom, SHA256: "pp", Bundle: "bundle.zip"},
	}
	assert.Equal(t, []sbom.Hash{{Alg: "SHA-256", Value: "jj"}}, primaryArtifactHashes(bundle, pom))
	// no bundle: the only binary, several binaries: none
	assert.Equal(t, []sbom.Hash{{Alg: "SHA-256", Value: "aa"}}, primaryArtifactHashes([]sbom.DistributionArtifact{{Name: "app.jar", SHA256: "aa", Type: "binary", Format: "jar"}}, ""))
	assert.Nil(t, primaryArtifactHashes([]sbom.DistributionArtifact{{Name: "linux_amd64", SHA256: "a", Type: "binary"}, {Name: "darwin_arm64", SHA256: "b", Type: "binary"}}, ""))
	assert.Nil(t, primaryArtifactHashes(nil, ""))
}

func TestSBOMMergeSyftJSON(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ModuleExecutionContextV1").Return(mavencommon.MavenTestData(map[string]string{}, false), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: listQuery}).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-module|sbom|syft.syft.json", Module: "my-module", Name: "syft.syft.json", Type: "sbom", Format: "syft-json"},
	}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "my-module|sbom|syft.syft.json"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{
		Bytes: fixture(t, "syft.syft.json"),
	}, nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: DistributionArtifactQuery}).Return([]*actionsdk.Artifact{}, nil)
	sdk.On("FileExistsV1", mock.Anything).Return(false)
	var spdx []byte
	sdk.On("ArtifactUploadV1", mock.Anything).Run(func(args mock.Arguments) {
		if req := args.Get(0).(actionsdk.ArtifactUploadRequest); req.Format == "spdx-json" {
			spdx = req.ContentBytes
		}
	}).Return("", "", nil)

	require.NoError(t, Action{Sdk: sdk}.Execute())
	// syft's own format is a regular merge input
	assert.Contains(t, string(spdx), `"name": "syft.syft.json"`)
	assert.Contains(t, string(spdx), `"software_contentType": "application/json"`)
	assert.Contains(t, string(spdx), `"hashValue": "3d3c42e5aac5ba805825da76410c181273ba90b1"`)
	assert.Contains(t, string(spdx), `"comment": "git commit the package is pinned to"`)
}

func TestRootSupplier(t *testing.T) {
	name, typ, supplierURL := rootSupplier(map[string]string{"NCI_PROJECT_PATH": "cidverse/sub/app", "NCI_REPOSITORY_URL": "https://gitlab.com/cidverse/sub/app"})
	assert.Equal(t, "cidverse/sub/app", name)
	assert.Equal(t, sbom.SupplierAgent, typ)
	assert.Equal(t, "https://gitlab.com/cidverse/sub/app", supplierURL)

	name, typ, supplierURL = rootSupplier(map[string]string{"NCI_PROJECT_PATH": "cidverse/app", "CID_SBOM_SUPPLIER": " ACME Inc. "})
	assert.Equal(t, "ACME Inc.", name)
	assert.Equal(t, sbom.SupplierOrganization, typ)
	assert.Empty(t, supplierURL)

	name, _, _ = rootSupplier(map[string]string{})
	assert.Empty(t, name)
}
