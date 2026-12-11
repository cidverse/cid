package virustotalscan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/malwarescan"
	"github.com/cidverse/cid/pkg/lib/virustotal"
)

const URI = "builtin://actions/virustotal-scan"

// Scanner identifies virustotal in the malware scan report
var Scanner = malwarescan.Scanner{ID: "virustotal", Name: "VirusTotal", URL: "https://www.virustotal.com"}

const (
	// DefaultMaxMalicious is the number of malicious verdicts tolerated per binary (single engines often flag go binaries)
	DefaultMaxMalicious = 2
	// DefaultTimeout is the time to wait for all analyses
	DefaultTimeout = 20 * time.Minute
)

type Action struct {
	Sdk actionsdk.SDKClient
	// Client overrides the virustotal client (tests), the api key is always taken from the environment
	Client *virustotal.Client
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name:        "virustotal-scan",
		Description: "Uploads the binary artifacts to VirusTotal and fails when an engine count above the threshold flags a binary as malicious.",
		Category:    "scan",
		Scope:       actionsdk.ActionScopeProject,
		Links: map[string]string{
			"VirusTotal API": "https://docs.virustotal.com/reference/overview",
		},
		Rules: []actionsdk.ActionRule{
			{
				Type:       "cel",
				Expression: `getMapValue(ENV, "VIRUSTOTAL_API_KEY") != ""`,
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: []actionsdk.ActionAccessEnv{
				{
					Name:        "VIRUSTOTAL_API_KEY",
					Description: "The VirusTotal API key. The scan is skipped when not set.",
					Secret:      true,
				},
				{
					Name:        "VIRUSTOTAL_MAX_MALICIOUS",
					Description: "The number of engines that may flag a binary as malicious before the scan fails (default 2).",
				},
				{
					Name:        "VIRUSTOTAL_TIMEOUT",
					Description: "The time to wait for all analyses to complete, as Go duration (default 20m).",
				},
			},
			Executables: []actionsdk.ActionAccessExecutable{},
			Network: []actionsdk.ActionAccessNetwork{
				{Host: "www.virustotal.com:443"},
			},
		},
		Input: actionsdk.ActionInput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type: "binary",
				},
			},
		},
		Output: actionsdk.ActionOutput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   malwarescan.ArtifactType,
					Format: malwarescan.ArtifactFormat,
				},
			},
		},
	}
}

func (a Action) Execute() (err error) {
	d, err := a.Sdk.ProjectExecutionContextV1()
	if err != nil {
		return err
	}

	// runtime safety net for plans generated with a key that is no longer available
	apiKey := d.Env["VIRUSTOTAL_API_KEY"]
	if apiKey == "" {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "no VIRUSTOTAL_API_KEY configured, skipping virustotal scan"})
		return nil
	}
	maxMalicious, err := envInt(d.Env, "VIRUSTOTAL_MAX_MALICIOUS", DefaultMaxMalicious)
	if err != nil {
		return err
	}
	timeout, err := envDuration(d.Env, "VIRUSTOTAL_TIMEOUT", DefaultTimeout)
	if err != nil {
		return err
	}

	client := virustotal.Client{}
	if a.Client != nil {
		client = *a.Client
	}
	client.APIKey = apiKey

	artifacts, err := a.Sdk.ArtifactListV1(actionsdk.ArtifactListRequest{Query: `artifact_type == "binary"`})
	if err != nil {
		return err
	}
	if len(artifacts) == 0 {
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "no binary artifacts found, skipping virustotal scan"})
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// look up known files and submit the others first, then wait for all analyses
	assetNames := common.ReleaseAssetNames(artifacts)
	results := make([]malwarescan.FileResult, len(artifacts))
	pending := map[int]string{}
	for i, artifact := range artifacts {
		name := assetNames[artifact.ArtifactID]
		file := actionsdk.JoinPath(d.Config.TempDir, name)
		if _, dlErr := a.Sdk.ArtifactDownloadV1(actionsdk.ArtifactDownloadRequest{ID: artifact.ArtifactID, TargetFile: file}); dlErr != nil {
			return fmt.Errorf("failed to retrieve artifact %s: %w", artifact.ArtifactID, dlErr)
		}
		digest, sumErr := common.SHA256File(file)
		if sumErr != nil {
			return fmt.Errorf("failed to hash %s: %w", name, sumErr)
		}
		results[i] = malwarescan.FileResult{Name: name, Module: artifact.Module, SHA256: digest, Link: virustotal.GUILink(digest)}

		report, lookupErr := client.FileReport(ctx, digest)
		if lookupErr == nil {
			_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "binary already analyzed by virustotal, using the latest analysis", Context: map[string]interface{}{"binary": name}})
			setReport(&results[i], report, maxMalicious)
			continue
		} else if !errors.Is(lookupErr, virustotal.ErrNotFound) {
			return fmt.Errorf("failed to look up %s: %w", name, lookupErr)
		}

		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "uploading binary to virustotal", Context: map[string]interface{}{"binary": name}})
		analysisID, upErr := client.Upload(ctx, file)
		if upErr != nil {
			return upErr
		}
		pending[i] = analysisID
	}

	for i := range results {
		analysisID, ok := pending[i]
		if !ok {
			continue
		}
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "waiting for virustotal analysis", Context: map[string]interface{}{"binary": results[i].Name}})
		report, waitErr := client.WaitForAnalysis(ctx, analysisID)
		if waitErr != nil {
			return fmt.Errorf("virustotal analysis of %s failed: %w", results[i].Name, waitErr)
		}
		setReport(&results[i], report, maxMalicious)
	}

	reportFile := malwarescan.FileName(Scanner.ID)
	content, err := json.MarshalIndent(malwarescan.Report{Scanner: Scanner, ScannedAt: time.Now().UTC(), Results: results}, "", "  ")
	if err != nil {
		return err
	}
	_, _, err = a.Sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{
		File:         actionsdk.JoinPath(d.Config.TempDir, reportFile),
		ContentBytes: content,
		Module:       malwarescan.Module,
		Type:         malwarescan.ArtifactType,
		Format:       malwarescan.ArtifactFormat,
	})
	if err != nil {
		return fmt.Errorf("failed to store %s: %w", reportFile, err)
	}

	var flagged []string
	for _, r := range results {
		level := "info"
		if r.Verdict != malwarescan.VerdictClean {
			level = "warn"
		}
		_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: level, Message: "virustotal result", Context: map[string]interface{}{
			"binary":     r.Name,
			"verdict":    r.Verdict,
			"malicious":  r.Stats.Malicious,
			"suspicious": r.Stats.Suspicious,
			"undetected": r.Stats.Undetected,
			"link":       r.Link,
		}})
		if r.Verdict == malwarescan.VerdictMalicious {
			flagged = append(flagged, fmt.Sprintf("%s (%d malicious)", r.Name, r.Stats.Malicious))
		}
	}
	if len(flagged) > 0 {
		return fmt.Errorf("virustotal flagged %d binaries as malicious (more than %d engines): %v", len(flagged), maxMalicious, flagged)
	}

	return nil
}

func setReport(r *malwarescan.FileResult, report virustotal.Report, maxMalicious int) {
	r.Stats = &malwarescan.Stats{
		Malicious:  report.Stats.Malicious,
		Suspicious: report.Stats.Suspicious,
		Undetected: report.Stats.Undetected,
		Harmless:   report.Stats.Harmless,
	}
	r.Verdict = verdict(*r.Stats, maxMalicious)
	r.Detections = nil
	for _, d := range report.Detections() {
		r.Detections = append(r.Detections, malwarescan.Detection{Engine: d.EngineName, Category: d.Category, Result: d.Result})
	}
	sort.Slice(r.Detections, func(i, j int) bool { return r.Detections[i].Engine < r.Detections[j].Engine })
}

// verdict maps the engine counts: malicious above the threshold, suspicious with any other detection, unknown without verdicts
func verdict(stats malwarescan.Stats, maxMalicious int) malwarescan.Verdict {
	switch {
	case stats.Malicious > maxMalicious:
		return malwarescan.VerdictMalicious
	case stats.Malicious > 0 || stats.Suspicious > 0:
		return malwarescan.VerdictSuspicious
	case stats.Undetected+stats.Harmless == 0:
		return malwarescan.VerdictUnknown
	default:
		return malwarescan.VerdictClean
	}
}

func envInt(env map[string]string, key string, def int) (int, error) {
	v := env[key]
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid %s %q: expected a non-negative number", key, v)
	}
	return n, nil
}

func envDuration(env map[string]string, key string, def time.Duration) (time.Duration, error) {
	v := env[key]
	if v == "" {
		return def, nil
	}
	dur, err := time.ParseDuration(v)
	if err != nil || dur <= 0 {
		return 0, fmt.Errorf("invalid %s %q: expected a duration like 20m", key, v)
	}
	return dur, nil
}
