package executable

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWithImagePrefix(t *testing.T) {
	ptr := &ContainerCandidate{Image: "ghcr.io/cidverse/syft:1.0.0", Digest: "sha256:abc"}
	candidates := []Executable{
		ContainerCandidate{Image: "ghcr.io/cidverse/trivy:0.60.0"},
		ptr,
		ContainerCandidate{Image: "ghcr.io/cidverse-other/tool:1.0.0"},
		ContainerCandidate{Image: "docker.io/library/alpine:3"},
		ExecCandidate{},
	}

	result := WithImagePrefix(candidates, "ghcr.io/cidverse", "registry.gitlab.com/cidverse/container-images/")
	assert.Equal(t, "registry.gitlab.com/cidverse/container-images/trivy:0.60.0", result[0].(ContainerCandidate).Image)
	assert.Equal(t, "registry.gitlab.com/cidverse/container-images/syft:1.0.0@sha256:abc", result[1].(*ContainerCandidate).Reference())
	assert.Equal(t, "ghcr.io/cidverse/syft:1.0.0", ptr.Image) // input is not modified
	assert.Equal(t, "ghcr.io/cidverse-other/tool:1.0.0", result[2].(ContainerCandidate).Image)
	assert.Equal(t, "docker.io/library/alpine:3", result[3].(ContainerCandidate).Image)
	assert.Equal(t, candidates[4], result[4])

	assert.Equal(t, candidates, WithImagePrefix(candidates, "ghcr.io/cidverse", "ghcr.io/cidverse"))
}
