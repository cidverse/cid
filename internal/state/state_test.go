package state

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInputAuditLogs(t *testing.T) {
	java := []AuditEvents{{Type: "command", Payload: map[string]string{"binary": "java"}}}
	syft := []AuditEvents{{Type: "command", Payload: map[string]string{"binary": "syft"}}}
	protoc := []AuditEvents{{Type: "command", Payload: map[string]string{"binary": "protoc"}}}
	s := ActionStateContext{StepAudits: map[string]StepAudit{
		"build": {AuditLog: java, ConsumedAuditLogs: map[string][]AuditEvents{"codegen": protoc}},
		"syft":  {AuditLog: syft},
		// merge consumed build and syft, carried in its state
		"merge": {ConsumedAuditLogs: map[string][]AuditEvents{"build": java, "codegen": protoc, "syft": syft}},
		"test":  {},
	}}

	assert.Equal(t, []StepAuditLog{
		{Step: "merge", Events: nil},
		{Step: "build", Events: java},
		{Step: "codegen", Events: protoc},
		{Step: "syft", Events: syft},
	}, s.InputAuditLogs([]string{"merge", "build", "sign", "sign"}, "sign"), "transitive, every step once, missing states and the step itself skipped")
}

func TestGetStateFromDirectoryAuditLogs(t *testing.T) {
	dir := t.TempDir()
	write := func(step string, state ActionStateContext) {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, step), 0o755))
		require.NoError(t, WriteStateFile(filepath.Join(dir, step, "state.json"), state))
	}
	write("build", ActionStateContext{
		Artifacts:         map[string]ActionArtifact{},
		AuditLog:          []AuditEvents{{Type: "command", Payload: map[string]string{"binary": "java"}}},
		ConsumedAuditLogs: map[string][]AuditEvents{"codegen": {{Type: "command", Payload: map[string]string{"binary": "protoc"}}}},
	})

	s := GetStateFromDirectory(dir)
	assert.Empty(t, s.AuditLog, "the loaded audit logs are not the current step's")
	assert.Equal(t, "java", s.StepAudits["build"].AuditLog[0].Payload["binary"])
	assert.Equal(t, "protoc", s.StepAudits["build"].ConsumedAuditLogs["codegen"][0].Payload["binary"])
}
