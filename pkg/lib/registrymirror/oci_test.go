package registrymirror

import (
	"testing"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/stretchr/testify/assert"
)

func TestOCIPrefix(t *testing.T) {
	gitlabCom := map[string]string{"CI_SERVER_HOST": "gitlab.com", "CI_REGISTRY": "registry.gitlab.com"}
	mirrors := map[string]actionsdk.RegistryMirror{actionsdk.RegistryCIDOCI: {URL: "https://registry.example.com:5000/cidverse/"}}

	assert.Equal(t, CIDOCIPrefix, OCIPrefix(nil, nil))
	assert.Equal(t, CIDOCIPrefix, OCIPrefix(nil, map[string]string{"GITHUB_ACTIONS": "true"}))
	assert.Equal(t, CIDOCIPrefix, OCIPrefix(nil, map[string]string{"CI_SERVER_HOST": "gitlab.example.com", "CI_REGISTRY": "registry.example.com"}))
	assert.Equal(t, GitLabCIDOCIPrefix, OCIPrefix(nil, gitlabCom))
	assert.Equal(t, "registry.example.com:5000/cidverse", OCIPrefix(mirrors, gitlabCom))
}

func TestValidateCIDImagesCredentials(t *testing.T) {
	assert.NoError(t, Validate(map[string]actionsdk.RegistryMirror{actionsdk.RegistryCIDOCI: {URL: "https://registry.example.com/cidverse"}}))
	assert.ErrorContains(t, Validate(map[string]actionsdk.RegistryMirror{
		actionsdk.RegistryCIDOCI: {URL: "https://registry.example.com/cidverse", Credentials: &actionsdk.RegistryMirrorCredentials{Password: "EXAMPLE_TOKEN"}},
	}), "credentials are not supported")
}
