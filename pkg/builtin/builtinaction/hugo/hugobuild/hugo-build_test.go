package hugobuild

import (
	"testing"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/stretchr/testify/assert"
)

func testModuleData(env map[string]string) *actionsdk.ModuleExecutionContextV1Response {
	return &actionsdk.ModuleExecutionContextV1Response{
		Module: &actionsdk.ProjectModule{
			ProjectDir:  "/my-project",
			ModuleDir:   "/my-project",
			Discovery:   []actionsdk.ProjectModuleDiscovery{{File: "/my-project/hugo.toml"}},
			Name:        "my-site",
			Slug:        "my-site",
			BuildSystem: "hugo",
		},
		Config: &actionsdk.ConfigV1Response{
			ProjectDir:  "/my-project",
			ArtifactDir: "/my-project/.dist",
			TempDir:     "/my-project/.tmp",
		},
		Env: env,
	}
}

func TestHugoBuild(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		command string
	}{
		{
			name: "github pages",
			env: map[string]string{
				"NCI_PROJECT_PAGES_URL": "https://cidverse.github.io/test-ssg-hugo/",
			},
			command: `hugo --gc --minify --source "/my-project" --destination "/my-project/.tmp/hugo-public" --baseURL "https://cidverse.github.io/test-ssg-hugo/"`,
		},
		{
			name:    "unknown url keeps config baseURL",
			env:     map[string]string{},
			command: `hugo --gc --minify --source "/my-project" --destination "/my-project/.tmp/hugo-public"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sdk := common.TestSetup(t)
			sdk.On("ModuleExecutionContextV1").Return(testModuleData(tt.env), nil)
			sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
				Command: tt.command,
				WorkDir: "/my-project",
				Env:     map[string]string{"HUGO_SECURITY_HTTP_URLS": remoteURLPolicy},
			}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)
			sdk.On("TARCreateV1", "/my-project/.tmp/hugo-public", "/my-project/.tmp/hugo-public.tar").Return(nil)
			sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{
				Module: "my-site",
				File:   "/my-project/.tmp/hugo-public.tar",
				Type:   "docs",
				Format: "tar",
			}).Return("", "", nil)

			action := Action{Sdk: sdk}
			assert.NoError(t, action.Execute())
		})
	}
}
