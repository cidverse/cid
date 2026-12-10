package rspressbuild

import (
	"testing"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/rspress/rspresscommon"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/stretchr/testify/assert"
)

func TestRspressBuild(t *testing.T) {
	tests := []struct {
		name           string
		env            map[string]string
		hasPackageJSON bool
		command        string
	}{
		{"pages url", map[string]string{"NCI_PROJECT_PAGES_URL": "https://cidverse.github.io/test-ssg-rspress/"}, false, `rspress build --base "/test-ssg-rspress/"`},
		{"override with package.json", map[string]string{"NCI_PROJECT_PAGES_URL": "https://cidverse.github.io/test-ssg-rspress/", "CID_SITE_URL": "https://docs.example.com"}, true, `rspress build --base "/"`},
		{"unknown url keeps config base", map[string]string{}, false, `rspress build`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := rspresscommon.TestModuleData()
			data.Env = tt.env

			sdk := common.TestSetup(t)
			sdk.On("ModuleExecutionContextV1").Return(data, nil)
			sdk.On("FileExistsV1", "/my-project/package.json").Return(tt.hasPackageJSON)
			if tt.hasPackageJSON {
				sdk.On("FileExistsV1", "/my-project/package-lock.json").Return(true)
				sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
					Command: "npm ci",
					WorkDir: "/my-project",
				}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)
			}
			sdk.On("ExecuteCommandV1", actionsdk.ExecuteCommandV1Request{
				Command: tt.command,
				WorkDir: "/my-project",
			}).Return(&actionsdk.ExecuteCommandV1Response{Code: 0}, nil)
			sdk.On("TARCreateV1", "/my-project/doc_build", "/my-project/.tmp/doc-build.tar").Return(nil)
			sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{
				Module: "my-docs",
				File:   "/my-project/.tmp/doc-build.tar",
				Type:   "docs",
				Format: "tar",
			}).Return("", "", nil)

			action := Action{Sdk: sdk}
			assert.NoError(t, action.Execute())
		})
	}
}
