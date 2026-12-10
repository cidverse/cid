package registrymirror

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidate(t *testing.T) {
	assert.NoError(t, Validate(nil))
	assert.NoError(t, Validate(map[string]actionsdk.RegistryMirror{
		actionsdk.RegistryMaven: {URL: "https://nexus.example.com/repository/maven-public/"},
		actionsdk.RegistryNpm:   {URL: "http://10.0.0.5:8081/npm/", Credentials: &actionsdk.RegistryMirrorCredentials{Username: "EXAMPLE_USER", Password: "EXAMPLE_PASSWORD"}},
		actionsdk.RegistryCargo: {URL: "https://nexus.example.com/cargo/", Credentials: &actionsdk.RegistryMirrorCredentials{Password: "EXAMPLE_CARGO_PASSWORD"}},
	}))

	for name, mirrors := range map[string]map[string]actionsdk.RegistryMirror{
		"unknown registry":        {"rubygems": {URL: "https://nexus.example.com/gems/"}},
		"relative url":            {actionsdk.RegistryMaven: {URL: "nexus.example.com/maven"}},
		"unsupported scheme":      {actionsdk.RegistryMaven: {URL: "file:///repo"}},
		"credentials in url":      {actionsdk.RegistryMaven: {URL: "https://user:pass@nexus.example.com/maven"}},
		"query":                   {actionsdk.RegistryMaven: {URL: "https://nexus.example.com/maven?x=1"}},
		"missing password":        {actionsdk.RegistryMaven: {URL: "https://nexus.example.com/maven", Credentials: &actionsdk.RegistryMirrorCredentials{Username: "EXAMPLE_USER"}}},
		"credential value as var": {actionsdk.RegistryMaven: {URL: "https://nexus.example.com/maven", Credentials: &actionsdk.RegistryMirrorCredentials{Password: "example-value!"}}},
	} {
		assert.Error(t, Validate(mirrors), name)
	}
}

func TestEndpoint(t *testing.T) {
	assert.Equal(t, "nexus.example.com:443", Endpoint(actionsdk.RegistryMirror{URL: "https://nexus.example.com/maven/"}))
	assert.Equal(t, "nexus.example.com:80", Endpoint(actionsdk.RegistryMirror{URL: "http://nexus.example.com"}))
	assert.Equal(t, "10.0.0.5:8081", Endpoint(actionsdk.RegistryMirror{URL: "http://10.0.0.5:8081/npm/"}))
}

func TestApplyNetwork(t *testing.T) {
	network := []actionsdk.ActionAccessNetwork{
		{Host: "proxy.golang.org:443", HTTPRules: actionsdk.HTTPReadOnly(), Registry: actionsdk.RegistryGo},
		{Host: "sum.golang.org:443", HTTPRules: actionsdk.HTTPReadOnly("/lookup/**"), Registry: actionsdk.RegistryGoSumDB},
		{Host: "storage.googleapis.com:443", HTTPRules: actionsdk.HTTPReadOnly("/proxy-golang-org-prod/**"), Registry: actionsdk.RegistryGo},
		{Host: "repo1.maven.org:443", Registry: actionsdk.RegistryMaven},
		{Host: "github.com:443"},
	}
	mirrors := map[string]actionsdk.RegistryMirror{
		actionsdk.RegistryGo:    {URL: "https://nexus.example.com/repository/go/"},
		actionsdk.RegistryMaven: {URL: "https://nexus.example.com/repository/maven/", Credentials: &actionsdk.RegistryMirrorCredentials{Username: "EXAMPLE_USER", Password: "EXAMPLE_PASSWORD"}},
		actionsdk.RegistryNpm:   {URL: "https://nexus.example.com/repository/npm/"}, // not used by the network
	}

	result, used := ApplyNetwork(network, mirrors)

	assert.Equal(t, []actionsdk.ActionAccessNetwork{
		{Host: "sum.golang.org:443", HTTPRules: actionsdk.HTTPReadOnly("/lookup/**"), Registry: actionsdk.RegistryGoSumDB}, // no go-sumdb mirror
		{Host: "github.com:443"},
		{Host: "nexus.example.com:443", HTTPRules: []actionsdk.ActionAccessNetworkHTTPRule{{Methods: []string{"GET", "HEAD"}}}}, // read-only like the go proxy, any path
		{Host: "nexus.example.com:443"}, // maven central allows every request
	}, result)
	assert.Equal(t, map[string]actionsdk.RegistryMirror{
		actionsdk.RegistryGo:    mirrors[actionsdk.RegistryGo],
		actionsdk.RegistryMaven: mirrors[actionsdk.RegistryMaven],
	}, used)
	assert.Equal(t, []string{"proxy.golang.org:443", "storage.googleapis.com:443", "repo1.maven.org:443"}, ReplacedHosts(network, mirrors))
	assert.Equal(t, []string{"EXAMPLE_PASSWORD", "EXAMPLE_USER"}, CredentialVariables(used))

	// without mirrors the network is unchanged
	result, used = ApplyNetwork(network, nil)
	assert.Equal(t, network, result)
	assert.Nil(t, used)
}

func TestCommandEnv(t *testing.T) {
	tempDir := t.TempDir()
	mirrors := map[string]actionsdk.RegistryMirror{
		actionsdk.RegistryGo:      {URL: "https://nexus.example.com/go/", Credentials: &actionsdk.RegistryMirrorCredentials{Username: "EXAMPLE_USER", Password: "EXAMPLE_PASSWORD"}},
		actionsdk.RegistryGoSumDB: {URL: "https://nexus.example.com/gosum/"},
		actionsdk.RegistryNpm:     {URL: "https://nexus.example.com/npm/", Credentials: &actionsdk.RegistryMirrorCredentials{Password: "EXAMPLE_NPM_PASSWORD"}},
		actionsdk.RegistryPyPI:    {URL: "https://nexus.example.com/pypi/simple/"},
		actionsdk.RegistryMaven:   {URL: "https://nexus.example.com/maven/", Credentials: &actionsdk.RegistryMirrorCredentials{Username: "EXAMPLE_USER", Password: "EXAMPLE_PASSWORD"}},
		actionsdk.RegistryTrivyDB: {URL: "https://registry.example.com:5000/aquasecurity/"},
		actionsdk.RegistryCargo:   {URL: "https://nexus.example.com/cargo/", Credentials: &actionsdk.RegistryMirrorCredentials{Password: "EXAMPLE_UNSET"}},
	}
	env := map[string]string{"EXAMPLE_USER": "example-user", "EXAMPLE_PASSWORD": "example", "EXAMPLE_NPM_PASSWORD": "example-npm"}

	cmd, err := CommandEnv(mirrors, env, tempDir)
	require.NoError(t, err)

	npmrc := filepath.Join(tempDir, NpmrcFile)
	assert.Equal(t, map[string]string{
		"GOPROXY":                        "https://example-user:example@nexus.example.com/go/",
		"GOSUMDB":                        "sum.golang.org https://nexus.example.com/gosum/",
		"NPM_CONFIG_REGISTRY":            "https://nexus.example.com/npm/",
		"YARN_REGISTRY":                  "https://nexus.example.com/npm/",
		"YARN_NPM_REGISTRY_SERVER":       "https://nexus.example.com/npm/",
		"NPM_CONFIG_USERCONFIG":          npmrc,
		"CID_MIRROR_NPM_AUTH":            "example-npm",
		"YARN_NPM_AUTH_TOKEN":            "example-npm",
		"PIP_INDEX_URL":                  "https://nexus.example.com/pypi/simple/",
		"UV_DEFAULT_INDEX":               "https://nexus.example.com/pypi/simple/",
		"MVNW_REPOURL":                   "https://nexus.example.com/maven",
		"MVNW_USERNAME":                  "example-user",
		"MVNW_PASSWORD":                  "example",
		"EXAMPLE_USER":                   "example-user",
		"EXAMPLE_PASSWORD":               "example",
		"TRIVY_DB_REPOSITORY":            "registry.example.com:5000/aquasecurity/trivy-db",
		"TRIVY_JAVA_DB_REPOSITORY":       "registry.example.com:5000/aquasecurity/trivy-java-db",
		"TRIVY_CHECKS_BUNDLE_REPOSITORY": "registry.example.com:5000/aquasecurity/trivy-checks",
	}, cmd.Env)
	assert.Contains(t, cmd.Secrets, "example")
	assert.Contains(t, cmd.Secrets, "example-npm")
	assert.Contains(t, cmd.Secrets, "https://example-user:example@nexus.example.com/go/")

	content, err := os.ReadFile(npmrc)
	require.NoError(t, err)
	assert.Equal(t, "registry=https://nexus.example.com/npm/\n//nexus.example.com/npm/:_authToken=${CID_MIRROR_NPM_AUTH}\n", string(content))
	assert.NotContains(t, string(content), "example-npm", "the npmrc must not contain the secret")
}

func TestMavenSettings(t *testing.T) {
	settings := MavenSettings(actionsdk.RegistryMirror{URL: "https://nexus.example.com/maven?a&b", Credentials: &actionsdk.RegistryMirrorCredentials{Username: "EXAMPLE_USER", Password: "EXAMPLE_PASSWORD"}})
	assert.Contains(t, settings, "<url>https://nexus.example.com/maven?a&amp;b</url>")
	assert.Contains(t, settings, "<mirrorOf>*</mirrorOf>")
	assert.Contains(t, settings, "<username>${env.EXAMPLE_USER}</username>")
	assert.Contains(t, settings, "<password>${env.EXAMPLE_PASSWORD}</password>")

	token := MavenSettings(actionsdk.RegistryMirror{URL: "https://nexus.example.com/maven", Credentials: &actionsdk.RegistryMirrorCredentials{Password: "EXAMPLE_PASSWORD"}})
	assert.Contains(t, token, "<value>Bearer ${env.EXAMPLE_PASSWORD}</value>")

	anonymous := MavenSettings(actionsdk.RegistryMirror{URL: "https://nexus.example.com/maven"})
	assert.NotContains(t, anonymous, "<servers>")
}

func TestGradleInitScript(t *testing.T) {
	script := GradleInitScript(&actionsdk.RegistryMirror{URL: "https://nexus.example.com/it's", Credentials: &actionsdk.RegistryMirrorCredentials{Username: "EXAMPLE_USER", Password: "EXAMPLE_PASSWORD"}}, nil)
	assert.Contains(t, script, `maven: [url: 'https://nexus.example.com/it\'s', username: 'EXAMPLE_USER', password: 'EXAMPLE_PASSWORD'],`)
	assert.Contains(t, script, "plugins: null,")
	assert.Contains(t, script, "beforeSettings")
}

func TestCargoConfig(t *testing.T) {
	assert.Equal(t, `# generated by cid: resolve crates through the configured registry mirror
[source.crates-io]
replace-with = "cid-mirror"

[registries.cid-mirror]
index = "sparse+https://nexus.example.com/cargo/"
`, CargoConfig(actionsdk.RegistryMirror{URL: "https://nexus.example.com/cargo"}))
}

func TestNuGetConfig(t *testing.T) {
	config := NuGetConfig(actionsdk.RegistryMirror{URL: "https://nexus.example.com/nuget/v3/index.json", Credentials: &actionsdk.RegistryMirrorCredentials{Password: "EXAMPLE_PASSWORD"}})
	assert.Contains(t, config, `<clear />`)
	assert.Contains(t, config, `<add key="cid-mirror" value="https://nexus.example.com/nuget/v3/index.json" protocolVersion="3" />`)
	assert.Contains(t, config, `<add key="Username" value="cid" />`)
	assert.Contains(t, config, `<add key="ClearTextPassword" value="%EXAMPLE_PASSWORD%" />`)
}

func TestGradleWrapperProperties(t *testing.T) {
	m := actionsdk.RegistryMirror{URL: "https://nexus.example.com/repository/gradle-distributions/"}
	content := "distributionBase=GRADLE_USER_HOME\ndistributionUrl=https\\://services.gradle.org/distributions/gradle-8.10-bin.zip\ndistributionSha256Sum=abc\n"

	result, ok := GradleWrapperProperties(content, m)
	assert.True(t, ok)
	assert.Equal(t, "distributionBase=GRADLE_USER_HOME\ndistributionUrl=https\\://nexus.example.com/repository/gradle-distributions/gradle-8.10-bin.zip\ndistributionSha256Sum=abc\n", result)

	custom := "distributionUrl=https\\://artifacts.example.com/gradle-8.10-bin.zip\n"
	result, ok = GradleWrapperProperties(custom, m)
	assert.False(t, ok)
	assert.Equal(t, custom, result)
}

func TestGradleWrapperCredentials(t *testing.T) {
	tempDir := t.TempDir()
	mirrors := map[string]actionsdk.RegistryMirror{
		actionsdk.RegistryGradleDists: {URL: "https://nexus.example.com/gradle/", Credentials: &actionsdk.RegistryMirrorCredentials{Username: "EXAMPLE_USER", Password: "EXAMPLE_PASSWORD"}},
	}
	password := ` example\ä=😀:x` + "\n"

	_, err := CommandEnv(mirrors, map[string]string{"EXAMPLE_USER": "example-user", "EXAMPLE_PASSWORD": password}, tempDir)
	require.NoError(t, err)

	content, err := os.ReadFile(filepath.Join(tempDir, GradleWrapperDir, "gradle.properties"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "systemProp.gradle.wrapperUser=example-user\n")
	assert.Contains(t, string(content), `systemProp.gradle.wrapperPassword=\ example\\\u00e4=\ud83d\ude00:x\n`+"\n")

	username, readPassword := GradleWrapperCredentials(tempDir)
	assert.Equal(t, "example-user", username)
	assert.Equal(t, password, readPassword)

	username, readPassword = GradleWrapperCredentials(t.TempDir())
	assert.Empty(t, username)
	assert.Empty(t, readPassword)
}
