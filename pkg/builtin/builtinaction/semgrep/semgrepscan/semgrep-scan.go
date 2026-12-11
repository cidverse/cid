package semgrepscan

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
)

const URI = "builtin://actions/semgrep-scan"

type Action struct {
	Sdk actionsdk.SDKClient
}

type Config struct {
	RuleSets []string `json:"rule_sets"`
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name:        "semgrep-scan",
		Description: "Scans the repository for security issues using semgrep.",
		Category:    "sast",
		Scope:       actionsdk.ActionScopeProject,
		Rules: []actionsdk.ActionRule{
			{
				Type:       "cel",
				Expression: `NCI_COMMIT_REF_TYPE == "branch" && PROJECT_MODULE_ROLES.exists(r, r != "site")`, // skip site-only projects
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: []actionsdk.ActionAccessEnv{
				{
					Name:        "SEMGREP_RULES",
					Description: "Whitespace-separated list of rule configs (see option --config), defaults to p/ci. Ignored when SEMGREP_APP_TOKEN is set, the rules configured in the Semgrep AppSec Platform are used instead.",
				},
				{
					Name:        "SEMGREP_APP_TOKEN",
					Description: "Semgrep AppSec Platform Token",
					Secret:      true,
				},
			},
			Executables: []actionsdk.ActionAccessExecutable{
				{
					Name: "semgrep",
				},
			},
			Network: []actionsdk.ActionAccessNetwork{
				{
					// rule downloads (/c/p/...) and, with SEMGREP_APP_TOKEN, the platform api (scan registration, findings)
					Host: "semgrep.dev:443",
					HTTPRules: append(actionsdk.HTTPReadOnly(),
						actionsdk.HTTPRule([]string{"POST", "PUT"}, "/api/**"),
					),
				},
			},
			Resources: []actionsdk.ActionAccessResource{
				actionsdk.ResourceSecurityEvents,
			},
		},
		Output: actionsdk.ActionOutput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   "report",
					Format: "sarif",
				},
			},
		},
	}
}

func (a Action) GetConfig(d *actionsdk.ProjectExecutionContextV1Response) (Config, error) {
	cfg := Config{}
	if err := common.ParseAndValidateConfig(d.Config.Config, d.Env, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (a Action) Execute() (err error) {
	// query action data
	d, err := a.Sdk.ProjectExecutionContextV1()
	if err != nil {
		return err
	}

	// parse config
	cfg, err := a.GetConfig(d)
	if err != nil {
		return err
	}

	// files
	reportFile := actionsdk.JoinPath(d.Config.TempDir, "semgrep.sarif.json")

	// rules, the --config flag takes precedence over the SEMGREP_RULES env var, so it needs to be resolved here
	if rules := strings.Fields(d.Env["SEMGREP_RULES"]); len(rules) > 0 {
		cfg.RuleSets = rules
	}
	if len(cfg.RuleSets) == 0 {
		cfg.RuleSets = []string{"p/ci"}
	}

	// scan
	var opts = []string{"semgrep", "ci"}
	if d.Env["SEMGREP_APP_TOKEN"] == "" {
		// semgrep ci uses the platform policies when logged in and rejects --config
		for _, config := range cfg.RuleSets {
			opts = append(opts, "--config", strconv.Quote(config))
		}
	}
	opts = append(opts, "--text", // output plain text format in stdout
		"--sarif-output="+strconv.Quote(reportFile), // output sarif format to file
		"--metrics=off",
		"--disable-version-check",
		"--exclude=.dist",
		"--exclude=.tmp",
		"--suppress-errors")

	// scan
	cmdResult, err := a.Sdk.ExecuteCommandV1(actionsdk.ExecuteCommandV1Request{
		Command: strings.Join(opts, " "),
		WorkDir: d.ProjectDir,
		Env: map[string]string{
			"SEMGREP_APP_TOKEN": d.Env["SEMGREP_APP_TOKEN"],
		},
	})
	if err != nil {
		return err
	} else if cmdResult.Code == 1 {
		// we ignore "blocking findings" here and leave this up to whatever consumes the report. See https://semgrep.dev/docs/cli-reference#exit-codes
	} else if cmdResult.Code != 0 {
		return fmt.Errorf("failed, exit code %d. error: %s", cmdResult.Code, cmdResult.Stderr)
	}

	// store report
	_, _, err = a.Sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{
		File:          reportFile,
		Type:          "report",
		Format:        "sarif",
		FormatVersion: "2.1.0",
	})
	if err != nil {
		return fmt.Errorf("failed to upload report %s: %w", reportFile, err)
	}

	return nil
}
