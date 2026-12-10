package gitlabpagespublish

import (
	"testing"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/stretchr/testify/assert"
)

func TestGitLabPagesPublish(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ProjectExecutionContextV1").Return(common.TestProjectData(), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: `artifact_type == "docs" && format == "tar"`}).Return([]*actionsdk.Artifact{
		{ArtifactID: "my-site|docs|/my-project/.tmp/hugo-public.tar", Module: "my-site", Type: "docs", Format: "tar"},
	}, nil)
	sdk.On("ArtifactDownloadV1", actionsdk.ArtifactDownloadRequest{
		ID:         "my-site|docs|/my-project/.tmp/hugo-public.tar",
		TargetFile: "/my-project/.tmp/public.tar",
	}).Return(&actionsdk.ArtifactDownloadResult{}, nil)
	sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{
		File:        "/my-project/.tmp/public.tar",
		Module:      "my-site",
		Type:        "pages",
		Format:      "tar",
		ExtractFile: true,
	}).Return("", "", nil)

	action := Action{Sdk: sdk}
	assert.NoError(t, action.Execute())
}
