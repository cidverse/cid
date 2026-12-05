package state

import (
	"maps"
	"slices"
	"time"

	"github.com/cidverse/repoanalyzer/analyzerapi"
)

// ActionArtifact contains information about generated artifacts
type ActionArtifact struct {
	BuildID       string `json:"build_id"`
	JobID         string `json:"job_id"`
	StepSlug      string `json:"step_slug"`
	ArtifactID    string `json:"id"`
	Module        string `json:"module"`
	Type          string `json:"type"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	Format        string `json:"format"`
	FormatVersion string `json:"format_version"`
	SHA256        string `json:"sha256"`
}

// AuditEvents contains information about all steps that were part of the build and deployment process
type AuditEvents struct {
	Timestamp time.Time         `json:"timestamp"`
	Type      string            `json:"type"`
	Payload   map[string]string `json:"payload"`
}

// ActionStateContext holds state information about executed actions / results (ie. generated artifacts)
type ActionStateContext struct {
	// Version of the serialized action state
	Version int `json:"version"`

	// Modules contains the project modules
	Modules []*analyzerapi.ProjectModule

	// Artifacts
	Artifacts map[string]ActionArtifact `json:"artifacts"`

	// Steps holds a list of all steps that were part of the pipeline
	AuditLog []AuditEvents `json:"audit_events"`

	// ConsumedAuditLogs are the audit logs of every step this step consumed the output of, transitively, by step slug
	// (InputAuditLogs at the end of the step): what built its inputs, carried along with the artifacts so that later
	// steps (sbom-merge, sigstore-sign) see the whole chain without downloading every earlier job.
	ConsumedAuditLogs map[string][]AuditEvents `json:"consumed_audit_events,omitempty"`

	// StepAudits are the audit trails of the step states loaded from the artifact directory (GetStateFromDirectory), by
	// step slug. Not persisted: AuditLog only covers the current step (its provenance), InputAuditLogs selects what the
	// current step consumed.
	StepAudits map[string]StepAudit `json:"-"`
}

// StepAudit is the audit trail of a loaded step state: what ran in the step (AuditLog) and what built its inputs
// (ConsumedAuditLogs).
type StepAudit struct {
	AuditLog          []AuditEvents
	ConsumedAuditLogs map[string][]AuditEvents
}

// StepAuditLog is the audit log of one step.
type StepAuditLog struct {
	Step   string
	Events []AuditEvents
}

// InputAuditLogs returns the audit logs of the steps whose output a step consumes (usesOutputOf, without the step itself)
// and, transitively, of the steps those consumed: each consumed step in the given order, followed by the steps it
// consumed (by slug). Every step is listed once.
func (s *ActionStateContext) InputAuditLogs(usesOutputOf []string, self string) []StepAuditLog {
	var result []StepAuditLog
	seen := map[string]bool{self: true}
	add := func(step string, events []AuditEvents) {
		if seen[step] {
			return
		}
		seen[step] = true
		result = append(result, StepAuditLog{Step: step, Events: events})
	}
	for _, step := range usesOutputOf {
		audit, ok := s.StepAudits[step]
		if !ok {
			continue // state not downloaded (e.g. the producing step was skipped)
		}
		add(step, audit.AuditLog)
		for _, upstream := range slices.Sorted(maps.Keys(audit.ConsumedAuditLogs)) {
			add(upstream, audit.ConsumedAuditLogs[upstream])
		}
	}
	return result
}
