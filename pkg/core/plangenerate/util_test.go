package plangenerate

import (
	"testing"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/core/catalog"
	"github.com/cidverse/repoanalyzer/analyzerapi"
	"github.com/stretchr/testify/assert"
)

func TestBuildStepIncludesModuleRepositories(t *testing.T) {
	actionNetwork := []actionsdk.ActionAccessNetwork{{Host: "proxy.golang.org:443"}}
	catalogAction := catalog.Action{URI: "builtin://actions/go-build"}
	catalogAction.Metadata.Name = "go-build"
	catalogAction.Metadata.Access.Network = actionNetwork
	module := &analyzerapi.ProjectModule{
		ID:            "github.com/example/project",
		Name:          "project",
		RootDirectory: "/project",
		Directory:     "/project",
		Repositories: []analyzerapi.ProjectRepository{
			analyzerapi.RepositoryGoProxy,
			{Type: analyzerapi.RepositoryTypeGit, URL: "ssh://git@git.example.com/org/repo.git"},
			{Type: analyzerapi.RepositoryTypeMaven, URL: "https://repo.example.com:8443/maven"},
		},
	}

	step := buildStep(catalogAction, catalog.WorkflowAction{Stage: "build"}, 0, "go-build", module, "", nil, nil, nil)

	assert.Equal(t, StepAccessNetwork{"proxy.golang.org:443", "git.example.com:22", "repo.example.com:8443"}, step.Access.Network)
	assert.Equal(t, []actionsdk.ActionAccessNetwork{{Host: "proxy.golang.org:443"}}, actionNetwork, "action metadata must not be modified")
}

func TestBuildStepIncludesNetworkURLEnv(t *testing.T) {
	catalogAction := catalog.Action{URI: "builtin://actions/gradle-publish"}
	catalogAction.Metadata.Name = "gradle-publish"
	catalogAction.Metadata.Access.Network = []actionsdk.ActionAccessNetwork{{Host: "central.sonatype.com:443"}}
	catalogAction.Metadata.Access.Environment = []actionsdk.ActionAccessEnv{
		{Name: "MAVEN_REPO_URL", NetworkURL: true},
		{Name: "MAVEN_REPO_RELEASE_URL", NetworkURL: true},
		{Name: "MAVEN_REPO_SNAPSHOT_URL", NetworkURL: true}, // secret, masked at plan time
		{Name: "MAVEN_REPO_MIRROR_URL", NetworkURL: true},   // unset
		{Name: "MAVEN_REPO_GITLAB_URL", NetworkURL: true},   // placeholder, only expanded by the CI system
		{Name: "MAVEN_REPO_PATH_URL", NetworkURL: true},     // placeholder in the path only, dropped as well
		{Name: "OTHER_URL"}, // not a network url
	}
	env := map[string]string{
		"MAVEN_REPO_URL":          "https://nexus.example.com/repository/maven-releases/",
		"MAVEN_REPO_RELEASE_URL":  "http://10.0.0.5:8081/releases",
		"MAVEN_REPO_SNAPSHOT_URL": "***",
		"MAVEN_REPO_GITLAB_URL":   "${CI_API_V4_URL}/projects/${CI_PROJECT_ID}/packages/maven",
		"MAVEN_REPO_PATH_URL":     "https://gitlab.example.com/api/v4/projects/$CI_PROJECT_ID/packages/maven",
		"OTHER_URL":               "https://other.example.com",
	}

	step := buildStep(catalogAction, catalog.WorkflowAction{Stage: "publish"}, 0, "gradle-publish", nil, "", env, nil, nil)

	assert.Equal(t, StepAccessNetwork{"central.sonatype.com:443", "nexus.example.com:443", "10.0.0.5:8081"}, step.Access.Network)
}

func TestBuildStepAddsPackagesResourceForGitHubPackages(t *testing.T) {
	catalogAction := catalog.Action{URI: "builtin://actions/gradle-publish"}
	catalogAction.Metadata.Name = "gradle-publish"
	catalogAction.Metadata.Access.Resources = []actionsdk.ActionAccessResource{actionsdk.ResourceReleases}
	catalogAction.Metadata.Access.Environment = []actionsdk.ActionAccessEnv{
		{Name: "MAVEN_REPO_URL", NetworkURL: true},
		{Name: "MAVEN_REPO_SNAPSHOT_URL", NetworkURL: true},
	}

	// other repositories get no packages permission
	step := buildStep(catalogAction, catalog.WorkflowAction{Stage: "publish"}, 0, "gradle-publish", nil, "", map[string]string{"MAVEN_REPO_URL": "https://nexus.example.com/repository/maven/"}, nil, nil)
	assert.Equal(t, []actionsdk.ActionAccessResource{actionsdk.ResourceReleases}, step.Access.Resources)

	// any url variable on GitHub Packages
	step = buildStep(catalogAction, catalog.WorkflowAction{Stage: "publish"}, 0, "gradle-publish", nil, "", map[string]string{
		"MAVEN_REPO_URL":          "https://nexus.example.com/repository/maven/",
		"MAVEN_REPO_SNAPSHOT_URL": "https://maven.pkg.github.com/octo/project",
	}, nil, nil)
	assert.Equal(t, []actionsdk.ActionAccessResource{actionsdk.ResourceReleases, actionsdk.ResourcePackages}, step.Access.Resources)
	assert.Equal(t, []actionsdk.ActionAccessResource{actionsdk.ResourceReleases}, catalogAction.Metadata.Access.Resources, "metadata must not be modified")
}

func TestURLHostAndPort(t *testing.T) {
	assert.Equal(t, "repo.example.com:443", urlHostAndPort(" https://repo.example.com/maven "))
	assert.Equal(t, "repo.example.com:80", urlHostAndPort("http://repo.example.com"))
	assert.Equal(t, "repo.example.com:8443", urlHostAndPort("https://user@repo.example.com:8443/maven"))
	assert.Equal(t, "[::1]:8080", urlHostAndPort("http://[::1]:8080/"))
	assert.Equal(t, "", urlHostAndPort("file:///tmp/repo"))
	assert.Equal(t, "", urlHostAndPort("***"))
	// invalid hosts / ports
	for _, value := range []string{
		"https://${CI_SERVER_HOST}/api/v4/projects/1/packages/maven",
		"https://$CI_SERVER_HOST/api/v4/projects/1/packages/maven",
		"https://nexus.example.com:${PORT}/repository/maven",
		"https://%24HOST/maven",
		"https://nexus.example.com:0/maven",
	} {
		assert.Equal(t, "", urlHostAndPort(value), value)
	}
	assert.Equal(t, "", urlHostAndPort(""))
}

func TestBuildStepReplacesMirroredRegistries(t *testing.T) {
	catalogAction := catalog.Action{URI: "builtin://actions/go-build"}
	catalogAction.Metadata.Name = "go-build"
	catalogAction.Metadata.Access.Network = []actionsdk.ActionAccessNetwork{
		{Host: "proxy.golang.org:443", HTTPRules: actionsdk.HTTPReadOnly(), Registry: actionsdk.RegistryGo},
		{Host: "sum.golang.org:443", Registry: actionsdk.RegistryGoSumDB},
	}
	catalogAction.Metadata.Access.Environment = []actionsdk.ActionAccessEnv{{Name: "EXAMPLE_PASSWORD", Secret: true}}
	module := &analyzerapi.ProjectModule{
		ID:            "github.com/example/project",
		Name:          "project",
		RootDirectory: "/project",
		Directory:     "/project",
		Repositories:  []analyzerapi.ProjectRepository{analyzerapi.RepositoryGoProxy},
	}
	mirrors := map[string]actionsdk.RegistryMirror{
		actionsdk.RegistryGo:    {URL: "https://nexus.example.com/repository/go/", Credentials: &actionsdk.RegistryMirrorCredentials{Username: "EXAMPLE_USER", Password: "EXAMPLE_PASSWORD"}},
		actionsdk.RegistryMaven: {URL: "https://nexus.example.com/repository/maven/"},
	}

	step := buildStep(catalogAction, catalog.WorkflowAction{Stage: "build"}, 0, "go-build", module, "", nil, nil, mirrors)

	// the go proxy (also declared by the module) is replaced by the read-only mirror, the sumdb has no mirror
	assert.Equal(t, StepAccessNetwork{"sum.golang.org:443", "http://nexus.example.com:443|GET,HEAD"}, step.Access.Network)
	assert.Equal(t, map[string]actionsdk.RegistryMirror{actionsdk.RegistryGo: mirrors[actionsdk.RegistryGo]}, step.Mirrors)
	assert.Equal(t, []StepAccessEnv{{Name: "EXAMPLE_PASSWORD", Secret: true}, {Name: "EXAMPLE_USER", Secret: true}}, step.Access.Environment)
}

func TestBuildStepAddsCIDImagesMirrorForExecutables(t *testing.T) {
	catalogAction := catalog.Action{URI: "builtin://actions/syft-sbom"}
	catalogAction.Metadata.Name = "syft-sbom"
	mirrors := map[string]actionsdk.RegistryMirror{actionsdk.RegistryCIDOCI: {URL: "https://registry.example.com/cidverse"}}

	step := buildStep(catalogAction, catalog.WorkflowAction{Stage: "build"}, 0, "syft-sbom", nil, "", nil, []actionsdk.ActionAccessExecutable{{Name: "syft"}}, mirrors)
	assert.Equal(t, mirrors, step.Mirrors)
	assert.Empty(t, step.Access.Network) // pull access is part of the global allow list

	step = buildStep(catalogAction, catalog.WorkflowAction{Stage: "build"}, 0, "syft-sbom", nil, "", nil, nil, mirrors)
	assert.Empty(t, step.Mirrors)
}
