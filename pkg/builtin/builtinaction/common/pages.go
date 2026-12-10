package common

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cidverse/cid/pkg/core/actionsdk"
)

const (
	ArtifactTypeDocs  = "docs"  // built static site (tar of the site root)
	ArtifactTypePages = "pages" // site prepared for a pages deployment, rendered into the CI job by the workflow generators
	PagesModuleEnv    = "CID_PAGES_MODULE"
)

// PagesBuildSystems are the build systems producing a docs artifact
var PagesBuildSystems = []string{"hugo", "rspress"}

// PagesRuleExpression selects projects with a static site on the given platform (NCI_REPOSITORY_HOST_TYPE)
func PagesRuleExpression(hostType string) string {
	return fmt.Sprintf(`NCI_REPOSITORY_HOST_TYPE == %q && PROJECT_BUILD_SYSTEMS.exists(b, b in ["%s"])`, hostType, strings.Join(PagesBuildSystems, `", "`))
}

// PagesModuleAccessEnv selects the module to deploy if several modules build a site
var PagesModuleAccessEnv = actionsdk.ActionAccessEnv{
	Name:        PagesModuleEnv,
	Description: "Module (slug) whose site is deployed to pages, required if several modules build a site.",
}

// PagesInput is the docs artifact consumed by the pages publish actions
var PagesInput = actionsdk.ActionInput{
	Artifacts: []actionsdk.ActionArtifactType{
		{Type: ArtifactTypeDocs, Format: "tar"},
	},
}

// PagesSourceArtifact returns the docs artifact to deploy: the only one, or the one of CID_PAGES_MODULE
func PagesSourceArtifact(sdk actionsdk.SDKClient, env map[string]string) (*actionsdk.Artifact, error) {
	artifacts, err := sdk.ArtifactListV1(actionsdk.ArtifactListRequest{Query: fmt.Sprintf(`artifact_type == %q && format == "tar"`, ArtifactTypeDocs)})
	if err != nil {
		return nil, err
	}

	if module := env[PagesModuleEnv]; module != "" {
		idx := slices.IndexFunc(artifacts, func(a *actionsdk.Artifact) bool { return a.Module == module })
		if idx < 0 {
			return nil, fmt.Errorf("no docs artifact found for module %q (%s)", module, PagesModuleEnv)
		}
		return artifacts[idx], nil
	}

	switch len(artifacts) {
	case 0:
		return nil, fmt.Errorf("no docs artifact found")
	case 1:
		return artifacts[0], nil
	default:
		modules := make([]string, 0, len(artifacts))
		for _, a := range artifacts {
			modules = append(modules, a.Module)
		}
		return nil, fmt.Errorf("several modules built a site (%s), select one via %s", strings.Join(modules, ", "), PagesModuleEnv)
	}
}
