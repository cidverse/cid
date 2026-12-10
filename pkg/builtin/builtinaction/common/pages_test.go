package common

import (
	"testing"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestPagesSourceArtifact(t *testing.T) {
	site := &actionsdk.Artifact{ArtifactID: "site|docs|a.tar", Module: "site"}
	docs := &actionsdk.Artifact{ArtifactID: "docs|docs|b.tar", Module: "docs"}

	tests := []struct {
		name      string
		artifacts []*actionsdk.Artifact
		env       map[string]string
		expected  *actionsdk.Artifact
		err       string
	}{
		{"single site", []*actionsdk.Artifact{site}, nil, site, ""},
		{"selected module", []*actionsdk.Artifact{site, docs}, map[string]string{PagesModuleEnv: "docs"}, docs, ""},
		{"several sites", []*actionsdk.Artifact{site, docs}, nil, nil, "several modules built a site (site, docs)"},
		{"unknown module", []*actionsdk.Artifact{site}, map[string]string{PagesModuleEnv: "docs"}, nil, `no docs artifact found for module "docs"`},
		{"no site", nil, nil, nil, "no docs artifact found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sdk := TestSetup(t)
			sdk.On("ArtifactListV1", mock.Anything).Return(tt.artifacts, nil)

			result, err := PagesSourceArtifact(sdk, tt.env)
			if tt.err != "" {
				assert.ErrorContains(t, err, tt.err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestPagesRuleExpression(t *testing.T) {
	assert.Equal(t, `NCI_REPOSITORY_HOST_TYPE == "github" && PROJECT_BUILD_SYSTEMS.exists(b, b in ["hugo", "rspress"])`, PagesRuleExpression("github"))
}
