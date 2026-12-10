package apptemplate

import (
	"testing"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderInstallDefault(t *testing.T) {
	script, err := Render("install.gohtml", NewInstallTemplateData("1.2.3", "abc", nil))
	require.NoError(t, err)

	assert.Contains(t, string(script), `BASE_URL='https://github.com/cidverse/cid/releases/download'`)
	assert.NotContains(t, string(script), "curl-auth")
}

func TestRenderInstallMirror(t *testing.T) {
	mirrors := map[string]actionsdk.RegistryMirror{
		actionsdk.RegistryCID: {URL: "https://nexus.example.com/repository/cid/", Credentials: &actionsdk.RegistryMirrorCredentials{Username: "EXAMPLE_USER", Password: "EXAMPLE_PASSWORD"}},
	}
	script, err := Render("install.gohtml", NewInstallTemplateData("1.2.3", "abc", mirrors))
	require.NoError(t, err)

	assert.Contains(t, string(script), `BASE_URL='https://nexus.example.com/repository/cid'`)
	assert.Contains(t, string(script), `if [[ -n "${EXAMPLE_PASSWORD:-}" && -n "${EXAMPLE_USER:-}" ]]; then`)
	assert.Contains(t, string(script), `CURL_AUTH="${EXAMPLE_USER}:${EXAMPLE_PASSWORD}"`)
	assert.Contains(t, string(script), `CURL_ARGS+=(--config "$TMP_DIR/curl-auth")`)
}

func TestRenderInstallMirrorToken(t *testing.T) {
	mirrors := map[string]actionsdk.RegistryMirror{
		actionsdk.RegistryCID: {URL: "https://nexus.example.com/cid", Credentials: &actionsdk.RegistryMirrorCredentials{Password: "EXAMPLE_TOKEN"}},
	}
	script, err := Render("install.gohtml", NewInstallTemplateData("1.2.3", "abc", mirrors))
	require.NoError(t, err)

	assert.Contains(t, string(script), `if [[ -n "${EXAMPLE_TOKEN:-}" ]]; then`)
	assert.Contains(t, string(script), `CURL_AUTH="token:${EXAMPLE_TOKEN}"`)
}

func TestShellQuote(t *testing.T) {
	assert.Equal(t, `'https://example.com/a'\''b'`, shellQuote("https://example.com/a'b"))
}
