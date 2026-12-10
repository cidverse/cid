package settings

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeConfig(t *testing.T, content string) string {
	file := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
	return file
}

func TestLoad(t *testing.T) {
	s, err := Load(writeConfig(t, `
mirrors:
  maven: { url: https://nexus.example.com/repository/maven-public/ }
  npm:
    url: https://nexus.example.com/repository/npm/
    credentials: { username: EXAMPLE_USER, password: EXAMPLE_PASSWORD }
`))
	require.NoError(t, err)
	assert.Equal(t, map[string]actionsdk.RegistryMirror{
		actionsdk.RegistryMaven: {URL: "https://nexus.example.com/repository/maven-public/"},
		actionsdk.RegistryNpm: {
			URL:         "https://nexus.example.com/repository/npm/",
			Credentials: &actionsdk.RegistryMirrorCredentials{Username: "EXAMPLE_USER", Password: "EXAMPLE_PASSWORD"},
		},
	}, s.Mirrors)
	assert.Len(t, s.Fingerprint(), 16)
}

func TestLoadEmpty(t *testing.T) {
	s, err := Load("")
	require.NoError(t, err)
	assert.Empty(t, s.Fingerprint())

	s, err = Load(writeConfig(t, ""))
	require.NoError(t, err)
	assert.Empty(t, s.Mirrors)
}

func TestLoadErrors(t *testing.T) {
	for name, content := range map[string]string{
		"unknown key":      "mirror:\n  maven: { url: https://nexus.example.com/ }\n",
		"unknown field":    "mirrors:\n  maven: { uri: https://nexus.example.com/ }\n",
		"unknown registry": "mirrors:\n  rubygems: { url: https://nexus.example.com/ }\n",
		"invalid url":      "mirrors:\n  maven: { url: nexus.example.com }\n",
	} {
		_, err := Load(writeConfig(t, content))
		assert.Error(t, err, name)
	}

	_, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	assert.Error(t, err)
}

func TestFingerprintChangesWithSettings(t *testing.T) {
	a := Settings{Mirrors: map[string]actionsdk.RegistryMirror{actionsdk.RegistryMaven: {URL: "https://a.example.com/"}}}
	b := Settings{Mirrors: map[string]actionsdk.RegistryMirror{actionsdk.RegistryMaven: {URL: "https://b.example.com/"}}}
	assert.NotEqual(t, a.Fingerprint(), b.Fingerprint())
	assert.Equal(t, a.Fingerprint(), a.Fingerprint())
}
