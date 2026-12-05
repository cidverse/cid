package builtin

import (
	"testing"

	"github.com/cidverse/cid/internal/state"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/core/plangenerate"
	"github.com/stretchr/testify/assert"
)

func TestInputTools(t *testing.T) {
	sdk := ActionSDK{
		Step: plangenerate.Step{Slug: "merge", UsesOutputOf: []string{"build", "build"}},
		State: &state.ActionStateContext{StepAudits: map[string]state.StepAudit{
			"build": {AuditLog: []state.AuditEvents{
				// builtin action: part of cid
				{Type: "action", Payload: map[string]string{"action": "builtin/gradle-build@0.1.0", "uri": "oci://"}},
				{Type: "command", Payload: map[string]string{"binary": "java", "version": "21.0.5", "uri": "oci://temurin@sha256:abc", "reference": "temurin:21"}},
				{Type: "action", Payload: map[string]string{"action": "cidverse/actions/custom@1.0.0", "uri": "oci://ghcr.io/x/custom@sha256:def", "reference": "ghcr.io/x/custom:1"}},
				{Type: "command", Payload: map[string]string{"binary": "git", "version": "2.47.0", "uri": "", "digest": "sha256:9a7"}},
			}, ConsumedAuditLogs: map[string][]state.AuditEvents{
				// build consumed codegen: transitively an input of this step
				"codegen": {{Type: "command", Payload: map[string]string{"binary": "protoc", "version": "29.0", "digest": "sha256:p"}}},
			}},
			// not consumed by this step
			"test": {AuditLog: []state.AuditEvents{{Type: "command", Payload: map[string]string{"binary": "junit", "version": "5"}}}},
		}},
	}

	assert.Equal(t, []actionsdk.ExecutedTool{
		{Step: "build", Type: "command", Name: "java", Version: "21.0.5", URI: "oci://temurin@sha256:abc", Reference: "temurin:21"},
		{Step: "build", Type: "action", Name: "cidverse/actions/custom", Version: "1.0.0", URI: "oci://ghcr.io/x/custom@sha256:def", Reference: "ghcr.io/x/custom:1"},
		{Step: "build", Type: "command", Name: "git", Version: "2.47.0", Digest: "sha256:9a7"},
		{Step: "codegen", Type: "command", Name: "protoc", Version: "29.0", Digest: "sha256:p"},
	}, sdk.inputTools())
	assert.Nil(t, ActionSDK{}.inputTools())
}
