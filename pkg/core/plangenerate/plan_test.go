package plangenerate

import (
	"testing"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/core/catalog"
	"github.com/stretchr/testify/assert"
)

// TestAssignStepDependenciesSkipsSelf: an action that consumes and produces the same artifact type (sbom-merge) depends
// on the other producers, never on itself.
func TestAssignStepDependenciesSkipsSelf(t *testing.T) {
	sbom := actionsdk.ActionArtifactType{Type: "sbom", Format: "cyclonedx-json"}

	producer := catalog.Action{URI: "builtin://actions/syft-sbom"}
	producer.Metadata.Name = "syft-sbom"
	producer.Metadata.Output.Artifacts = []actionsdk.ActionArtifactType{sbom}

	merger := catalog.Action{URI: "builtin://actions/sbom-merge"}
	merger.Metadata.Name = "sbom-merge"
	merger.Metadata.Input.Artifacts = []actionsdk.ActionArtifactType{sbom}
	merger.Metadata.Output.Artifacts = []actionsdk.ActionArtifactType{sbom}

	steps := assignStepDependencies([]Step{
		{Name: "syft-sbom", Slug: "syft-sbom", Stage: "package", Action: producer.URI},
		{Name: "sbom-merge", Slug: "sbom-merge", Stage: "package", Action: merger.URI},
	}, PlanContext{
		Stages:   []string{"package"},
		Registry: catalog.Config{Actions: []catalog.Action{producer, merger}},
	})

	assert.Empty(t, steps[0].RunAfter)
	assert.Equal(t, []string{"syft-sbom"}, steps[1].RunAfter)
	assert.Equal(t, []string{"syft-sbom"}, steps[1].UsesOutputOf)
}
