package sbom

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizePURL(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		// maven default qualifier type=jar (cyclonedx-maven-plugin) equals no qualifier (syft)
		{"pkg:maven/org.slf4j/slf4j-api@2.0.13?type=jar", "pkg:maven/org.slf4j/slf4j-api@2.0.13", true},
		{"pkg:maven/org.slf4j/slf4j-api@2.0.13", "pkg:maven/org.slf4j/slf4j-api@2.0.13", true},
		// non-default qualifiers are identity, sorted
		{"pkg:maven/org.lwjgl/lwjgl@3.3.3?type=jar&classifier=natives-linux", "pkg:maven/org.lwjgl/lwjgl@3.3.3?classifier=natives-linux", true},
		{"pkg:maven/a/b@1?type=pom", "pkg:maven/a/b@1?type=pom", true},
		// maven is case-sensitive
		{"pkg:maven/Org.Example/Lib@1.0", "pkg:maven/Org.Example/Lib@1.0", true},
		// location qualifiers are dropped
		{"pkg:npm/lodash@4.17.21?download_url=https://registry.npmjs.org/x.tgz", "pkg:npm/lodash@4.17.21", true},
		// npm scope, escaped and case folded
		{"pkg:npm/%40Scope/Web-Asset@1.2.3", "pkg:npm/@scope/web-asset@1.2.3", true},
		{"pkg:npm/@scope/web-asset@1.2.3", "pkg:npm/@scope/web-asset@1.2.3", true},
		// pypi name normalization
		{"pkg:pypi/Typing_Extensions@4.12.2", "pkg:pypi/typing-extensions@4.12.2", true},
		// golang module path, type case folding
		{"pkg:GOLANG/github.com/Foo/Bar@v1.2.3", "pkg:golang/github.com/foo/bar@v1.2.3", true},
		// subpath kept
		{"pkg:golang/github.com/foo/bar@v1.2.3#sub/pkg/", "pkg:golang/github.com/foo/bar@v1.2.3#sub/pkg", true},
		// no version
		{"pkg:cargo/serde", "pkg:cargo/serde", true},
		// invalid
		{"", "", false},
		{"maven/a/b@1", "", false},
		{"pkg:maven", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, ok := NormalizePURL(tt.in)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestComponentKey(t *testing.T) {
	assert.Equal(t, "pkg:maven/a/b@1", ComponentKey(CdxComponent{Name: "b", PURL: "pkg:maven/a/b@1?type=jar"}))
	assert.Equal(t, "name:org.example/lib@1.0", ComponentKey(CdxComponent{Group: "org.example", Name: "lib", Version: "1.0"}))
	assert.Equal(t, "name:lib", ComponentKey(CdxComponent{Name: "lib"}))
	assert.Equal(t, "", ComponentKey(CdxComponent{}))
}
