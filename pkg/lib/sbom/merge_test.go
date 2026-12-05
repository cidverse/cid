package sbom

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fixtureInputs(t *testing.T) []Input {
	t.Helper()
	var inputs []Input
	// syft first on purpose: the merge must still order the build plugin input first
	for _, name := range []string{"syft.cdx.json", "maven.cdx.json"} {
		content, err := os.ReadFile(filepath.Join("testdata", name))
		require.NoError(t, err)
		inputs = append(inputs, Input{Name: name, SHA256: "sha-" + name, Format: "cyclonedx-json", FormatVersion: "1.6", Content: content})
	}
	return inputs
}

func mergeFixtures(t *testing.T) *Document {
	t.Helper()
	doc, err := MergeCycloneDX(MergeOptions{Name: "my-module", Version: "1.0.0", BaseDir: "/builds/acme/my-module"}, fixtureInputs(t))
	require.NoError(t, err)
	return doc
}

type testEdge struct {
	from, typ, to string
	inputs        []int
	inferred      bool
}

func testEdges(doc *Document) []testEdge {
	var edges []testEdge
	for _, e := range doc.Edges {
		edges = append(edges, testEdge{e.From, e.Type, e.To, e.Inputs, e.Inferred})
	}
	return edges
}

func cdxInput(name string, content string) Input {
	return Input{Name: name, Format: "cyclonedx-json", Content: []byte(content)}
}

func TestMergeCycloneDX(t *testing.T) {
	doc := mergeFixtures(t)

	// inputs: build plugin before scanner
	require.Len(t, doc.Inputs, 2)
	assert.Equal(t, "maven.cdx.json", doc.Inputs[0].Name)
	assert.False(t, doc.Inputs[0].Scanner)
	assert.Equal(t, []string{"org.cyclonedx/cyclonedx-maven-plugin@2.9.1"}, doc.Inputs[0].Tools)
	assert.Equal(t, 3, doc.Inputs[0].Components) // subject (the root) + 2 components
	assert.Equal(t, "syft.cdx.json", doc.Inputs[1].Name)
	assert.True(t, doc.Inputs[1].Scanner)
	assert.Equal(t, []string{"anchore/syft@1.46.0"}, doc.Inputs[1].Tools)
	assert.Equal(t, 5, doc.Inputs[1].Components) // 4 packages (one of them the root) + 1 file

	// packages: root first, then sorted by key, duplicates merged across purl spellings
	var keys []string
	for _, p := range doc.Packages {
		keys = append(keys, p.Key)
	}
	assert.Equal(t, []string{
		RootKey,
		"file:.github/workflows/ci.yml",
		"pkg:maven/com.google.guava/guava@33.0.0-jre",
		"pkg:maven/org.junit.jupiter/junit-jupiter-api@5.10.2",
		"pkg:maven/org.slf4j/slf4j-api@2.0.13",
		"pkg:npm/@scope/web-asset@1.2.3",
	}, keys)

	// found by both: fields merged, evidence per input
	slf4j := doc.Package("pkg:maven/org.slf4j/slf4j-api@2.0.13")
	require.NotNil(t, slf4j)
	assert.Equal(t, "pkg:maven/org.slf4j/slf4j-api@2.0.13?type=jar", slf4j.PURL) // build plugin wins
	assert.Equal(t, []string{"pkg:maven/org.slf4j/slf4j-api@2.0.13?type=jar", "pkg:maven/org.slf4j/slf4j-api@2.0.13"}, slf4j.PURLs)
	assert.Equal(t, "QOS.ch", slf4j.Supplier) // publisher as fallback
	assert.Equal(t, []int{0, 1}, slf4j.SourceInputs())
	assert.Equal(t, "required", slf4j.Scope())
	assert.Equal(t, []Hash{{Alg: "SHA-256", Value: "e7c2a48e8515ba1f49fa637d57b4e2f590b3f5bcf81d6d1a5bb0d1d1c1e1f1a1"}}, slf4j.Hashes)
	assert.Equal(t, []string{"cpe:2.3:a:slf4j:slf4j-api:2.0.13:*:*:*:*:*:*:*"}, slf4j.CPEs)
	require.Len(t, slf4j.Licenses, 1)
	assert.Equal(t, License{Kind: "id", Value: "MIT", Inputs: []int{0, 1}}, *slf4j.Licenses[0])
	// no confidence unless the input reports one
	assert.Equal(t, Source{Input: 0, Technique: TechniqueManifestAnalysis, Scope: "required"}, slf4j.Sources[0])
	assert.Equal(t, Source{Input: 1, Technique: TechniqueManifestAnalysis, Value: "java-pom-cataloger"}, slf4j.Sources[1])
	// description and external references carried over
	assert.Equal(t, "The slf4j API", slf4j.Description)
	assert.Equal(t, []ExternalRef{
		{Type: "website", URL: "http://www.slf4j.org"},
		{Type: "vcs", URL: "https://github.com/qos-ch/slf4j"},
		{Type: "bom", URL: "https://example.com/slf4j.cdx.json"},
	}, slf4j.ExternalRefs)

	// the root is the module: the maven project (the build plugin's subject) and syft's pom package merged into it
	root := doc.Package(RootKey)
	require.NotNil(t, root)
	assert.Equal(t, "my-module", root.Name)
	assert.Equal(t, "1.0.0", root.Version)
	assert.Equal(t, "application", root.Type)
	assert.Equal(t, "com.example", root.Group)
	assert.Equal(t, "pkg:maven/com.example/my-module@1.0.0?type=jar", root.PURL)
	assert.Equal(t, []string{"pkg:maven/com.example/my-module@1.0.0?type=jar", "pkg:maven/com.example/my-module@1.0.0"}, root.PURLs)
	assert.Equal(t, []int{0, 1}, root.SourceInputs())
	require.Len(t, root.Licenses, 1)
	assert.Equal(t, License{Kind: "id", Value: "Apache-2.0", Inputs: []int{1}}, *root.Licenses[0])
	assert.Nil(t, doc.Package("pkg:maven/com.example/my-module@1.0.0"))

	// syft's file component: a file, path relative to the module
	file := doc.Package("file:.github/workflows/ci.yml")
	require.NotNil(t, file)
	assert.True(t, file.File)
	assert.Equal(t, ".github/workflows/ci.yml", file.Name)
	assert.Equal(t, []Hash{{Alg: "SHA-1", Value: "0f343b0931126a20f133d67c2b018a3b5a4b7c1d"}}, file.Hashes)

	// scanner only: technique from the cataloger
	guava := doc.Package("pkg:maven/com.google.guava/guava@33.0.0-jre")
	require.NotNil(t, guava)
	assert.Equal(t, TechniqueBinaryAnalysis, guava.Sources[0].Technique)
	assert.Equal(t, "", guava.Scope())

	// build plugin only
	junit := doc.Package("pkg:maven/org.junit.jupiter/junit-jupiter-api@5.10.2")
	require.NotNil(t, junit)
	assert.Equal(t, []int{0}, junit.SourceInputs())
	assert.Equal(t, "optional", junit.Scope())
	assert.Equal(t, "JUnit", junit.Supplier)

	// edges: the maven project's dependencies are the root's, syft's root -> project edge vanished (same package),
	// everything without relationship (file, guava, npm asset: syft only) is linked to the root as inferred `contains`
	assert.Equal(t, []testEdge{
		{RootKey, EdgeContains, "file:.github/workflows/ci.yml", []int{1}, true},
		{RootKey, EdgeContains, "pkg:maven/com.google.guava/guava@33.0.0-jre", []int{1}, true},
		{RootKey, EdgeContains, "pkg:npm/@scope/web-asset@1.2.3", []int{1}, true},
		{RootKey, EdgeDependsOn, "pkg:maven/org.junit.jupiter/junit-jupiter-api@5.10.2", []int{0}, false},
		{RootKey, EdgeDependsOn, "pkg:maven/org.slf4j/slf4j-api@2.0.13", []int{0}, false},
	}, testEdges(doc))
}

func TestMergeCycloneDXInvalidInput(t *testing.T) {
	_, err := MergeCycloneDX(MergeOptions{Name: "x"}, []Input{{Name: "bad.json", Content: []byte(`{"spdxVersion":"SPDX-2.3"}`)}})
	assert.ErrorContains(t, err, "bad.json")
}

func TestMergeCycloneDXLegacyTools(t *testing.T) {
	content := []byte(`{
		"bomFormat": "CycloneDX", "specVersion": "1.4",
		"metadata": {"tools": [{"vendor": "CycloneDX", "name": "cyclonedx-gradle-plugin", "version": "1.8.2"}]},
		"components": [{"type": "library", "name": "lib", "version": "1.0", "purl": "pkg:maven/org.example/lib@1.0"}]
	}`)
	doc, err := MergeCycloneDX(MergeOptions{Name: "x"}, []Input{{Name: "gradle.cdx.json", Content: content}})
	require.NoError(t, err)
	require.Len(t, doc.Tools, 1)
	assert.Equal(t, "CycloneDX/cyclonedx-gradle-plugin@1.8.2", doc.Tools[0].ID)
	assert.False(t, doc.Tools[0].Scanner)
}

func TestMergeCycloneDXEvidenceFromInput(t *testing.T) {
	content := []byte(`{
		"bomFormat": "CycloneDX", "specVersion": "1.5",
		"components": [{"type": "library", "name": "lib", "purl": "pkg:npm/lib@1.0",
			"evidence": {"identity": {"field": "purl", "methods": [{"technique": "hash-comparison", "confidence": 0.5}]}}}]
	}`)
	doc, err := MergeCycloneDX(MergeOptions{Name: "x"}, []Input{{Name: "other.cdx.json", Content: content}})
	require.NoError(t, err)
	lib := doc.Package("pkg:npm/lib@1.0")
	require.NotNil(t, lib)
	assert.Equal(t, "hash-comparison", lib.Sources[0].Technique)
	require.NotNil(t, lib.Sources[0].Confidence)
	assert.Equal(t, 0.5, *lib.Sources[0].Confidence)
	// no tools listed: placeholder tool
	assert.Equal(t, "unknown", doc.Tools[0].ID)
}

func TestMergeCycloneDXHashConflict(t *testing.T) {
	_, err := MergeCycloneDX(MergeOptions{Name: "x"}, []Input{
		cdxInput("maven.cdx.json", `{"bomFormat": "CycloneDX", "specVersion": "1.6",
			"metadata": {"tools": {"components": [{"name": "cyclonedx-maven-plugin"}]}},
			"components": [{"name": "lib", "purl": "pkg:maven/org.example/lib@1.0?type=jar",
				"hashes": [{"alg": "SHA-256", "content": "aaaa"}, {"alg": "SHA-1", "content": "1111"}]}]}`),
		cdxInput("syft.cdx.json", `{"bomFormat": "CycloneDX", "specVersion": "1.6",
			"metadata": {"tools": {"components": [{"name": "syft"}]}},
			"components": [{"name": "lib", "purl": "pkg:maven/org.example/lib@1.0",
				"hashes": [{"alg": "SHA-256", "content": "bbbb"}, {"alg": "SHA-1", "content": "1111"}]}]}`),
	})

	var conflictErr *ConflictError
	require.ErrorAs(t, err, &conflictErr)
	require.Len(t, conflictErr.Conflicts, 1) // SHA-1 agrees
	assert.Equal(t, Conflict{
		Package: "pkg:maven/org.example/lib@1.0",
		Kind:    "hash",
		Values: map[string][]string{
			"SHA-256:aaaa": {"maven.cdx.json"},
			"SHA-256:bbbb": {"syft.cdx.json"},
		},
	}, conflictErr.Conflicts[0])
	assert.ErrorContains(t, err, "pkg:maven/org.example/lib@1.0: conflicting hash: SHA-256:aaaa (maven.cdx.json) vs SHA-256:bbbb (syft.cdx.json)")
}

func TestMergeCycloneDXHashCaseIsNoConflict(t *testing.T) {
	doc, err := MergeCycloneDX(MergeOptions{Name: "x"}, []Input{
		cdxInput("a.cdx.json", `{"bomFormat": "CycloneDX", "components": [{"name": "lib", "purl": "pkg:npm/lib@1.0", "hashes": [{"alg": "sha-256", "content": "ABCD"}]}]}`),
		cdxInput("b.cdx.json", `{"bomFormat": "CycloneDX", "components": [{"name": "lib", "purl": "pkg:npm/lib@1.0", "hashes": [{"alg": "SHA-256", "content": "abcd"}]}]}`),
	})
	require.NoError(t, err)
	assert.Equal(t, []Hash{{Alg: "SHA-256", Value: "abcd"}}, doc.Package("pkg:npm/lib@1.0").Hashes)
}

func TestMergeCycloneDXRepositoryConflict(t *testing.T) {
	_, err := MergeCycloneDX(MergeOptions{Name: "x"}, []Input{
		cdxInput("a.cdx.json", `{"bomFormat": "CycloneDX", "components": [{"name": "lib", "purl": "pkg:maven/org.example/lib@1.0?repository_url=https://repo.internal.example/maven"}]}`),
		cdxInput("b.cdx.json", `{"bomFormat": "CycloneDX", "components": [{"name": "lib", "purl": "pkg:maven/org.example/lib@1.0?repository_url=https%3A%2F%2Frepo.maven.apache.org%2Fmaven2"}]}`),
	})

	var conflictErr *ConflictError
	require.ErrorAs(t, err, &conflictErr)
	require.Len(t, conflictErr.Conflicts, 1)
	assert.Equal(t, "repository", conflictErr.Conflicts[0].Kind)
	assert.Equal(t, map[string][]string{
		"https://repo.internal.example/maven":  {"a.cdx.json"},
		"https://repo.maven.apache.org/maven2": {"b.cdx.json"},
	}, conflictErr.Conflicts[0].Values)
}

func TestMergeCycloneDXRepositoryKeptWithoutConflict(t *testing.T) {
	// one tool reports the repository, the other doesn't (or with another spelling): same package, all spellings kept
	doc, err := MergeCycloneDX(MergeOptions{Name: "x"}, []Input{
		cdxInput("a.cdx.json", `{"bomFormat": "CycloneDX", "components": [{"name": "lib", "purl": "pkg:maven/org.example/lib@1.0?type=jar"}]}`),
		cdxInput("b.cdx.json", `{"bomFormat": "CycloneDX", "components": [{"name": "lib", "purl": "pkg:maven/org.example/lib@1.0?repository_url=https://Repo.Internal.example/maven/"}]}`),
		cdxInput("c.cdx.json", `{"bomFormat": "CycloneDX", "components": [{"name": "lib", "purl": "pkg:maven/org.example/lib@1.0?repository_url=https://repo.internal.example/maven"}]}`),
	})
	require.NoError(t, err)
	lib := doc.Package("pkg:maven/org.example/lib@1.0")
	require.NotNil(t, lib)
	assert.Equal(t, []string{
		"pkg:maven/org.example/lib@1.0?type=jar",
		"pkg:maven/org.example/lib@1.0?repository_url=https://Repo.Internal.example/maven/",
		"pkg:maven/org.example/lib@1.0?repository_url=https://repo.internal.example/maven",
	}, lib.PURLs)
}

func TestMergeCycloneDXLinkUnreachableTopOnly(t *testing.T) {
	// a -> b without a path from the root: only a is linked, b stays reachable through a
	doc, err := MergeCycloneDX(MergeOptions{Name: "x"}, []Input{
		cdxInput("syft.cdx.json", `{"bomFormat": "CycloneDX",
			"metadata": {"tools": {"components": [{"name": "syft"}]}},
			"components": [
				{"bom-ref": "b", "name": "b", "purl": "pkg:npm/a-child@1.0"},
				{"bom-ref": "a", "name": "a", "purl": "pkg:npm/b-parent@1.0"}
			],
			"dependencies": [{"ref": "a", "dependsOn": ["b"]}]}`),
	})
	require.NoError(t, err)
	assert.Equal(t, []testEdge{
		{RootKey, EdgeContains, "pkg:npm/b-parent@1.0", []int{0}, true},
		{"pkg:npm/b-parent@1.0", EdgeDependsOn, "pkg:npm/a-child@1.0", []int{0}, false},
	}, testEdges(doc))
}

func TestMergeCycloneDXMethodWithoutConfidence(t *testing.T) {
	doc, err := MergeCycloneDX(MergeOptions{Name: "x"}, []Input{cdxInput("other.cdx.json", `{"bomFormat": "CycloneDX",
		"components": [{"name": "lib", "purl": "pkg:npm/lib@1.0",
			"evidence": {"identity": [{"field": "purl", "methods": [{"technique": "filename"}]}]}}]}`)})
	require.NoError(t, err)
	source := doc.Package("pkg:npm/lib@1.0").Sources[0]
	assert.Equal(t, "filename", source.Technique)
	assert.Nil(t, source.Confidence, "a missing confidence must not become 0")
}

func TestMergeCycloneDXRootPURL(t *testing.T) {
	// published coordinates win over the build plugin subject (cyclonedx-gradle-plugin uses the project name)
	doc, err := MergeCycloneDX(MergeOptions{Name: "lib", Version: "1.0.0", RootPURL: "pkg:maven/org.example/published-lib@1.0.0"}, []Input{
		cdxInput("gradle.cdx.json", `{"bomFormat": "CycloneDX",
			"metadata": {"tools": {"components": [{"name": "cyclonedx-gradle-plugin"}]},
				"component": {"bom-ref": "p", "type": "library", "group": "org.example", "name": "project-name", "version": "1.0.0",
					"purl": "pkg:maven/org.example/project-name@1.0.0?project_path=%3A"}},
			"components": [{"bom-ref": "d", "name": "dep", "purl": "pkg:maven/org.example/dep@2.0"}],
			"dependencies": [{"ref": "p", "dependsOn": ["d"]}]}`),
	})
	require.NoError(t, err)
	root := doc.Package(RootKey)
	assert.Equal(t, "pkg:maven/org.example/published-lib@1.0.0", root.PURL)
	assert.Equal(t, []string{"pkg:maven/org.example/published-lib@1.0.0", "pkg:maven/org.example/project-name@1.0.0?project_path=%3A"}, root.PURLs)
	assert.Equal(t, "library", root.Type)
	assert.Len(t, doc.Packages, 2) // root + dep
	assert.Equal(t, []testEdge{{RootKey, EdgeDependsOn, "pkg:maven/org.example/dep@2.0", []int{0}, false}}, testEdges(doc))
}

func TestMergeCycloneDXSeveralSubjectsStayPackages(t *testing.T) {
	// two build plugin subjects (e.g. several projects): no single one is the module, both are contained in the root
	subject := func(name string) string {
		return `{"bomFormat": "CycloneDX", "metadata": {"tools": {"components": [{"name": "cyclonedx-gradle-plugin"}]},
			"component": {"name": "` + name + `", "purl": "pkg:maven/org.example/` + name + `@1.0"}}}`
	}
	doc, err := MergeCycloneDX(MergeOptions{Name: "x"}, []Input{cdxInput("a.cdx.json", subject("a")), cdxInput("b.cdx.json", subject("b"))})
	require.NoError(t, err)
	assert.Equal(t, "application", doc.Package(RootKey).Type)
	assert.Equal(t, []testEdge{
		{RootKey, EdgeContains, "pkg:maven/org.example/a@1.0", []int{0}, false},
		{RootKey, EdgeContains, "pkg:maven/org.example/b@1.0", []int{1}, false},
	}, testEdges(doc))
}

func TestRelativePath(t *testing.T) {
	assert.Equal(t, ".github/workflows/ci.yml", relativePath("/builds/acme/app/.github/workflows/ci.yml", "/builds/acme/app"))
	assert.Equal(t, ".github/workflows/ci.yml", relativePath("/builds/acme/app/.github/workflows/ci.yml", "/builds/acme/app/"))
	assert.Equal(t, "/other/file", relativePath("/other/file", "/builds/acme/app"))
	assert.Equal(t, "gradle/wrapper/gradle-wrapper.jar", relativePath("./gradle/wrapper/gradle-wrapper.jar", ""))
	assert.Equal(t, "/builds/acme/application/x", relativePath("/builds/acme/application/x", "/builds/acme/app"))
}

func TestMergeCycloneDXBuildTime(t *testing.T) {
	doc, err := MergeCycloneDX(MergeOptions{Name: "app", BaseDir: "/src/app"}, []Input{
		cdxInput("syft.cdx.json", `{"bomFormat": "CycloneDX", "metadata": {"tools": {"components": [{"name": "syft"}]}},
			"components": [
				{"name": "actions/checkout", "version": "v4", "purl": "pkg:github/actions/checkout@v4", "properties": [
					{"name": "syft:location:0:path", "value": "/.github/workflows/ci.yml"},
					{"name": "syft:package:type", "value": "github-action"}]},
				{"name": "org/workflow", "version": "v1", "purl": "pkg:github/org/workflow@v1",
					"properties": [{"name": "syft:package:type", "value": "github-action-workflow"}]},
				{"name": "setup-go", "version": "v5", "purl": "pkg:githubactions/actions/setup-go@v5"},
				{"name": "gradle-wrapper", "version": "UNKNOWN", "purl": "pkg:maven/gradle-wrapper/gradle-wrapper", "properties": [
					{"name": "syft:metadata:virtualPath", "value": "/gradle/wrapper/gradle-wrapper.jar"},
					{"name": "syft:location:0:path", "value": "/gradle/wrapper/gradle-wrapper.jar"}]},
				{"name": "shipped", "version": "1.0", "purl": "pkg:maven/org.example/shipped@1.0", "properties": [
					{"name": "syft:location:0:path", "value": "/gradle/wrapper/x.jar"},
					{"name": "syft:location:1:path", "value": "/libs/shipped.jar"}]},
				{"type": "file", "name": "/src/app/.github/workflows/ci.yml"},
				{"type": "file", "name": "/src/app/src/main/resources/data.json"}
			]}`),
	})
	require.NoError(t, err)

	lifecycle := map[string]string{}
	for _, p := range doc.Packages {
		lifecycle[p.Key] = p.Lifecycle
	}
	assert.Equal(t, map[string]string{
		RootKey:                                   "",
		"pkg:github/actions/checkout@v4":          LifecycleBuild,
		"pkg:github/org/workflow@v1":              LifecycleBuild,
		"pkg:githubactions/actions/setup-go@v5":   LifecycleBuild,
		"pkg:maven/gradle-wrapper/gradle-wrapper": LifecycleBuild,
		"pkg:maven/org.example/shipped@1.0":       "", // also found outside of build tooling
		"file:.github/workflows/ci.yml":           LifecycleBuild,
		"file:src/main/resources/data.json":       "",
	}, lifecycle)

	// tools are used by the build, build files contained in it, both scoped to the build
	scopes := map[string]string{}
	for _, e := range doc.Edges {
		assert.Equal(t, RootKey, e.From)
		assert.True(t, e.Inferred)
		scopes[e.To] = e.Type + "/" + e.Scope
	}
	assert.Equal(t, map[string]string{
		"pkg:github/actions/checkout@v4":          "usesTool/build",
		"pkg:github/org/workflow@v1":              "usesTool/build",
		"pkg:githubactions/actions/setup-go@v5":   "usesTool/build",
		"pkg:maven/gradle-wrapper/gradle-wrapper": "usesTool/build",
		"pkg:maven/org.example/shipped@1.0":       "contains/",
		"file:.github/workflows/ci.yml":           "contains/build",
		"file:src/main/resources/data.json":       "contains/",
	}, scopes)

	// GitHub repositories are supplied by their owning account
	assert.Equal(t, "actions", doc.Package("pkg:github/actions/checkout@v4").Supplier)
	assert.Equal(t, SupplierAgent, doc.Package("pkg:github/actions/checkout@v4").SupplierType)
	assert.Equal(t, "actions", doc.Package("pkg:githubactions/actions/setup-go@v5").Supplier)

	// maven packages are supplied by the owner of their groupId, syft's wrapper jar guesses by the tool vendor
	shipped := doc.Package("pkg:maven/org.example/shipped@1.0")
	assert.Equal(t, "org.example", shipped.Supplier)
	assert.Equal(t, SupplierAgent, shipped.SupplierType)
	wrapper := doc.Package("pkg:maven/gradle-wrapper/gradle-wrapper")
	assert.Equal(t, "Gradle", wrapper.Supplier)
	assert.Equal(t, SupplierOrganization, wrapper.SupplierType)
	assert.Equal(t, "https://gradle.org", wrapper.SupplierURL)
}

func TestMergeCycloneDXRuntimeDependencies(t *testing.T) {
	// compileOnly lombok (and what only it pulls in) is build-time, slf4j and what it pulls in ships
	input := cdxInput("gradle.cdx.json", `{"bomFormat": "CycloneDX",
		"metadata": {"tools": {"components": [{"name": "cyclonedx-gradle-plugin"}]},
			"component": {"bom-ref": "app", "name": "app", "purl": "pkg:maven/org.example/app@1.0"}},
		"components": [
			{"bom-ref": "slf4j", "name": "slf4j-api", "purl": "pkg:maven/org.slf4j/slf4j-api@2.0.20?type=jar"},
			{"bom-ref": "lombok", "name": "lombok", "purl": "pkg:maven/org.projectlombok/lombok@1.18.48?type=jar"},
			{"bom-ref": "shared", "name": "shared", "purl": "pkg:maven/org.example/shared@1.0"},
			{"bom-ref": "only-lombok", "name": "only-lombok", "purl": "pkg:maven/org.example/only-lombok@1.0"}
		],
		"dependencies": [
			{"ref": "app", "dependsOn": ["slf4j", "lombok"]},
			{"ref": "slf4j", "dependsOn": ["shared"]},
			{"ref": "lombok", "dependsOn": ["shared", "only-lombok"]}
		]}`)
	doc, err := MergeCycloneDX(MergeOptions{Name: "app", RuntimeDependencies: []string{"pkg:maven/org.slf4j/slf4j-api"}}, []Input{input})
	require.NoError(t, err)
	assert.Equal(t, "", doc.Package("pkg:maven/org.slf4j/slf4j-api@2.0.20").Lifecycle)
	assert.Equal(t, "", doc.Package("pkg:maven/org.example/shared@1.0").Lifecycle) // also reachable through slf4j
	assert.Equal(t, LifecycleBuild, doc.Package("pkg:maven/org.projectlombok/lombok@1.18.48").Lifecycle)
	assert.Equal(t, LifecycleBuild, doc.Package("pkg:maven/org.example/only-lombok@1.0").Lifecycle)
	for _, e := range doc.Edges {
		if e.From == RootKey && e.To == "pkg:maven/org.projectlombok/lombok@1.18.48" {
			assert.Equal(t, LifecycleBuild, e.Scope)
		} else {
			assert.Empty(t, e.Scope, "%s -> %s", e.From, e.To)
		}
	}

	// unknown runtime dependencies (no published pom): nothing is classified
	doc, err = MergeCycloneDX(MergeOptions{Name: "app"}, []Input{input})
	require.NoError(t, err)
	assert.Empty(t, doc.Package("pkg:maven/org.projectlombok/lombok@1.18.48").Lifecycle)
}

func TestVersionlessKey(t *testing.T) {
	assert.Equal(t, "pkg:maven/org.slf4j/slf4j-api", versionlessKey("pkg:maven/org.slf4j/slf4j-api@2.0.20"))
	assert.Equal(t, "pkg:maven/org.slf4j/slf4j-api", versionlessKey("pkg:maven/org.slf4j/slf4j-api@2.0.20?classifier=x"))
	assert.Equal(t, "pkg:npm/@scope/lib", versionlessKey("pkg:npm/@scope/lib@1.0"))
	assert.Equal(t, "pkg:npm/@scope/lib", versionlessKey("pkg:npm/@scope/lib"))
}

func TestMergeCycloneDXArchiveHashFromFile(t *testing.T) {
	// syft reports the wrapper jar twice: as package without hashes and as file with hashes
	doc, err := MergeCycloneDX(MergeOptions{Name: "app", BaseDir: "/builds/acme/app", RootHashes: []Hash{{Alg: "SHA-256", Value: "root"}}}, []Input{
		cdxInput("syft.cdx.json", `{"bomFormat": "CycloneDX", "metadata": {"tools": {"components": [{"name": "syft"}]}},
			"components": [
				{"name": "gradle-wrapper", "purl": "pkg:maven/gradle-wrapper/gradle-wrapper",
					"properties": [{"name": "syft:metadata:virtualPath", "value": "/gradle/wrapper/gradle-wrapper.jar"}]},
				{"name": "inner", "purl": "pkg:maven/org.example/inner@1.0",
					"properties": [{"name": "syft:metadata:virtualPath", "value": "/gradle/wrapper/gradle-wrapper.jar:inner.jar"}]},
				{"type": "file", "name": "/builds/acme/app/gradle/wrapper/gradle-wrapper.jar",
					"hashes": [{"alg": "SHA-1", "content": "4F4AD3"}, {"alg": "SHA-256", "content": "81A82A"}]}
			]}`),
	})
	require.NoError(t, err)
	assert.Equal(t, []Hash{{Alg: "SHA-1", Value: "4f4ad3"}, {Alg: "SHA-256", Value: "81a82a"}}, doc.Package("pkg:maven/gradle-wrapper/gradle-wrapper").Hashes)
	assert.Empty(t, doc.Package("pkg:maven/org.example/inner@1.0").Hashes, "a package inside the archive is not the archive")
	assert.Equal(t, []Hash{{Alg: "SHA-256", Value: "root"}}, doc.Package(RootKey).Hashes)
}

func TestMergeBuildTools(t *testing.T) {
	jdk := "pkg:oci/temurin@sha256%3Aabc?repository_url=ghcr.io/example/temurin&tag=21"
	doc, err := MergeCycloneDX(MergeOptions{Name: "x", BuildTools: []BuildTool{
		{Name: "cid", Version: "1.0.0", PURL: "pkg:github/cidverse/cid@v1.0.0", Hashes: []Hash{{Alg: "SHA-256", Value: "c1d"}}, Supplier: "cidverse", SupplierType: SupplierAgent},
		{Name: "temurin", Version: "21.0.5", PURL: jdk, Hashes: []Hash{{Alg: "SHA-256", Value: "abc"}}, Comment: "ran in cid step(s): build"},
		// no purl: identified by name and version
		{Name: "gitleaks", Version: "8.0.0"},
	}}, []Input{
		cdxInput("app.cdx.json", `{"bomFormat": "CycloneDX", "components": [{"name": "lib", "version": "1.0", "purl": "pkg:maven/org.example/lib@1.0"}]}`),
	})
	require.NoError(t, err)

	key, _ := NormalizePURL(jdk)
	tool := doc.Package(key)
	require.NotNil(t, tool)
	assert.Equal(t, LifecycleBuild, tool.Lifecycle)
	assert.Equal(t, "application", tool.Type)
	assert.Equal(t, "21.0.5", tool.Version)
	assert.Equal(t, []Hash{{Alg: "SHA-256", Value: "abc"}}, tool.Hashes)
	assert.Equal(t, "ran in cid step(s): build", tool.Comment)
	assert.Equal(t, "cidverse", doc.Package("pkg:github/cidverse/cid@v1.0.0").Supplier)
	assert.NotNil(t, doc.Package("tool:gitleaks@8.0.0"))
	assert.Equal(t, "", doc.Package("pkg:maven/org.example/lib@1.0").Lifecycle) // shipped packages are untouched

	tools := map[string]*Edge{}
	for _, e := range doc.Edges {
		if e.Type == EdgeUsesTool {
			tools[e.To] = e
		}
	}
	require.Contains(t, tools, key)
	assert.Equal(t, RootKey, tools[key].From)
	assert.Equal(t, LifecycleBuild, tools[key].Scope)
	assert.False(t, tools[key].Inferred) // cid knows the tool ran
	assert.Contains(t, tools, "pkg:github/cidverse/cid@v1.0.0")
	assert.Contains(t, tools, "tool:gitleaks@8.0.0")

	spdx, err := WriteSPDX3(doc, WriteOptions{Namespace: "urn:test:"})
	require.NoError(t, err)
	assert.Contains(t, string(spdx), `"comment": "ran in cid step(s): build"`)
	cdx, err := WriteCycloneDX(doc, WriteOptions{Namespace: "urn:test:"})
	require.NoError(t, err)
	assert.Contains(t, string(cdx), `"scope": "excluded"`)
	assert.NotContains(t, string(cdx), `"dependsOn": [`+"\n"+`        "pkg:github/cidverse/cid@v1.0.0"`) // a tool is no dependency
}
