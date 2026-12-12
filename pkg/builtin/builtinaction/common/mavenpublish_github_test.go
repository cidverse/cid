package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGitHubPackagesCredentials(t *testing.T) {
	env := map[string]string{"GITHUB_ACTOR": "octocat", "GITHUB_TOKEN": "ghs_token"}
	url := "https://maven.pkg.github.com/octo/project"

	user, pass := GitHubPackagesCredentials(url, "", "", env)
	assert.Equal(t, "octocat", user)
	assert.Equal(t, "ghs_token", pass)

	// configured credentials win
	user, pass = GitHubPackagesCredentials(url, "deployer", "pat", env)
	assert.Equal(t, "deployer", user)
	assert.Equal(t, "pat", pass)

	// any user is accepted with the job token
	user, pass = GitHubPackagesCredentials(url, "", "", map[string]string{"GITHUB_TOKEN": "ghs_token"})
	assert.Equal(t, "github-actions", user)
	assert.Equal(t, "ghs_token", pass)

	// other repositories are left alone
	user, pass = GitHubPackagesCredentials("https://nexus.example.com/repository/maven/", "", "", env)
	assert.Empty(t, user)
	assert.Empty(t, pass)
}
