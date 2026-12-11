package changelogcommon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewReleaseVerification(t *testing.T) {
	github := NewReleaseVerification("https://github.com/cidverse/cid/", "release.intoto.sigstore.json")
	require.NotNil(t, github)
	assert.True(t, github.GitHub)
	assert.Equal(t, "cidverse/cid", github.Repository)
	assert.Equal(t, `^https://github\.com/cidverse/cid/`, github.CertificateIdentityRegexp)
	assert.Equal(t, "https://token.actions.githubusercontent.com", github.CertificateOIDCIssuer)

	gitlab := NewReleaseVerification("https://gitlab.com/group/sub/project", "release.intoto.sigstore.json")
	require.NotNil(t, gitlab)
	assert.False(t, gitlab.GitHub)
	assert.Equal(t, `^https://gitlab\.com/group/sub/project//`, gitlab.CertificateIdentityRegexp)
	assert.Equal(t, "https://gitlab.com", gitlab.CertificateOIDCIssuer)

	assert.Nil(t, NewReleaseVerification("https://gitlab.example.com/group/project", "release.intoto.sigstore.json"))
	assert.Nil(t, NewReleaseVerification("", "release.intoto.sigstore.json"))
}
