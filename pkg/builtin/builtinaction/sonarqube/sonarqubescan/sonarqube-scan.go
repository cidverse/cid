package sonarqubescan

import (
	"fmt"
	"os"
	"strings"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/sonarqube/sonarqubecommon"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/util"
	"github.com/cidverse/repoanalyzer/analyzerapi"

	"github.com/gosimple/slug"
)

const URI = "builtin://actions/sonarqube-scan"

type Action struct {
	Sdk actionsdk.SDKClient
}

type Config struct {
	SonarHostURL       string `json:"sonar_host_url"  env:"SONAR_HOST_URL"`
	SonarOrganization  string `json:"sonar_organization"  env:"SONAR_ORGANIZATION"`
	SonarProjectKey    string `json:"sonar_project_key"  env:"SONAR_PROJECTKEY"`
	SonarDefaultBranch string `json:"sonar_default_branch"  env:"SONAR_DEFAULT_BRANCH"`
	SonarToken         string `json:"sonar_token"  env:"SONAR_TOKEN"`
}

func (a Action) Metadata() actionsdk.ActionMetadata {
	return actionsdk.ActionMetadata{
		Name:        "sonarqube-scan",
		Description: "Scans the repository for security issues using SonarQube.",
		Category:    "sast",
		Scope:       actionsdk.ActionScopeProject,
		Links: map[string]string{
			"Test Coverage Parameters":  "https://docs.sonarsource.com/sonarqube-server/latest/analyzing-source-code/test-coverage/overview/",
			"Test Execution Parameters": "https://docs.sonarsource.com/sonarqube-server/latest/analyzing-source-code/test-coverage/test-execution-parameters/",
		},
		Rules: []actionsdk.ActionRule{
			{
				Type:       "cel",
				Expression: `NCI_COMMIT_REF_TYPE == "branch" && getMapValue(ENV, "SONAR_TOKEN") != "" && PROJECT_MODULE_ROLES.exists(r, r != "site")`, // skip site-only projects
			},
		},
		Access: actionsdk.ActionAccess{
			Environment: []actionsdk.ActionAccessEnv{
				{
					Name:        "SONAR_HOST_URL",
					Description: `The SonarQube host URL.`,
				},
				{
					Name:        "SONAR_ORGANIZATION",
					Description: `The SonarQube organization.`,
				},
				{
					Name:        "SONAR_PROJECTKEY",
					Description: `The SonarQube project key.`,
				},
				{
					Name:        "SONAR_DEFAULT_BRANCH",
					Description: `The SonarQube default branch.`,
				},
				{
					Name:        "SONAR_REGION",
					Description: `Can be used to switch to the US-based SonarCloud instance.`,
				},
				{
					Name:        "SONAR_TOKEN",
					Description: `The SonarQube authentication token.`,
					Required:    true,
					Secret:      true,
				},
			},
			Executables: []actionsdk.ActionAccessExecutable{
				{
					Name: "sonar-scanner",
				},
			},
			Network: []actionsdk.ActionAccessNetwork{
				{
					Host: "sonarcloud.io:443",
				},
				{
					Host: "api.sonarcloud.io:443",
				},
				{
					Host: "scanner.sonarcloud.io:443",
				},
			},
		},
		Input: actionsdk.ActionInput{
			Artifacts: []actionsdk.ActionArtifactType{
				{
					Type:   "report",
					Format: "junit",
				},
				{
					Type:   "report",
					Format: "cobertura",
				},
				{
					Type:   "report",
					Format: "jacoco",
				},
				{
					Type:   "report",
					Format: "trx",
				},
				{
					Type:   "report",
					Format: "go-coverage",
				},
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
	if cfg.SonarHostURL == "" {
		cfg.SonarHostURL = "https://sonarcloud.io"
	}
	if cfg.SonarProjectKey == "" {
		cfg.SonarProjectKey = slug.Make(d.Env["NCI_REPOSITORY_HOST_SERVER"]) + "-" + d.Env["NCI_PROJECT_ID"]
	}
	if cfg.SonarDefaultBranch == "" {
		cfg.SonarDefaultBranch = util.FirstNonEmpty([]string{d.Env["NCI_PROJECT_DEFAULT_BRANCH"], "main"})
	}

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

	// ensure that the default branch is configured correctly
	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "creating project and setting default branch if missing", Context: map[string]interface{}{"default-branch": cfg.SonarDefaultBranch, "host": cfg.SonarHostURL, "project-key": cfg.SonarProjectKey, "organization": cfg.SonarOrganization}})
	err = sonarqubecommon.PrepareProject(cfg.SonarHostURL, cfg.SonarToken, cfg.SonarOrganization, cfg.SonarProjectKey, d.Env["NCI_PROJECT_NAME"], d.Env["NCI_PROJECT_DESCRIPTION"], cfg.SonarDefaultBranch)
	if err != nil {
		return fmt.Errorf("failed to prepare sonarqube project: %w", err)
	}

	// run scan
	scanArgs := []string{
		`-D sonar.host.url=` + cfg.SonarHostURL,
		`-D sonar.projectKey=` + cfg.SonarProjectKey,
		`-D sonar.projectName=` + d.Env["NCI_PROJECT_NAME"],
		`-D sonar.sources=.`,
	}
	if cfg.SonarOrganization != "" {
		scanArgs = append(scanArgs, `-D sonar.organization=`+cfg.SonarOrganization)
	}

	// set version
	if d.Env["NCI_COMMIT_REF_TYPE"] == "tag" {
		scanArgs = append(scanArgs, `-D sonar.projectVersion=`+d.Env["NCI_COMMIT_REF_NAME"])
	}

	// publish sarif reports to sonarqube
	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "debug", Message: fmt.Sprintf("query artifacts with %s", "type == \"report\"")})
	artifacts, err := a.Sdk.ArtifactListV1(actionsdk.ArtifactListRequest{Query: `artifact_type == "report"`})
	if err != nil {
		return fmt.Errorf("failed to list report artifacts: %w", err)
	}
	files := make(map[string][]string)
	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: fmt.Sprintf("found %d reports with type == report", len(artifacts))})
	for _, artifact := range artifacts {
		targetFile := actionsdk.JoinPath(d.Config.TempDir, fmt.Sprintf("%s-%s", artifact.Module, artifact.Name))
		_, dlErr := a.Sdk.ArtifactDownloadV1(actionsdk.ArtifactDownloadRequest{
			ID:         artifact.ArtifactID,
			TargetFile: targetFile,
		})
		if dlErr != nil {
			_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: "failed to retrieve report", Context: map[string]interface{}{"artifact": fmt.Sprintf("%s-%s", artifact.Module, artifact.Name)}})
			continue
		}

		if artifact.Format == "sarif" {
			files["sarif"] = append(files["sarif"], targetFile)
		} else if artifact.Format == "go-coverage" && artifact.FormatVersion == "out" {
			files["go-coverage-out"] = append(files["go-coverage-out"], targetFile)
		} else if artifact.Format == "go-coverage" && artifact.FormatVersion == "json" {
			files["go-coverage-json"] = append(files["go-coverage-json"], targetFile)
		} else if artifact.Format == "jacoco" {
			files["java-jacoco"] = append(files["java-jacoco"], targetFile)
		} else if artifact.Format == "cobertura" {
			files["cobertura"] = append(files["cobertura"], targetFile)
		} else if artifact.Format == "junit" {
			files["junit"] = append(files["junit"], targetFile)
		} else if artifact.Format == "trx" {
			files["trx"] = append(files["trx"], targetFile)
		}
	}
	if len(files["sarif"]) > 0 {
		scanArgs = append(scanArgs, `-D sonar.sarifReportPaths=`+strings.Join(files["sarif"], ","))
	}
	if len(files["go-coverage-out"]) > 0 {
		scanArgs = append(scanArgs, `-D sonar.go.coverage.reportPaths=`+strings.Join(files["go-coverage-out"], ","))
	}
	if len(files["go-coverage-json"]) > 0 {
		scanArgs = append(scanArgs, `-D sonar.go.tests.reportPaths=`+strings.Join(files["go-coverage-json"], ","))
	}
	if len(files["java-jacoco"]) > 0 {
		scanArgs = append(scanArgs, `-D sonar.coverage.jacoco.xmlReportPaths=`+strings.Join(files["java-jacoco"], ","))
	}
	if len(files["cobertura"]) > 0 {
		scanArgs = append(scanArgs, `-D sonar.python.coverage.reportPaths=`+strings.Join(files["cobertura"], ","))
	}
	if len(files["junit"]) > 0 {
		scanArgs = append(scanArgs, `-D sonar.junit.reportPaths=`+strings.Join(files["junit"], ","))
	}
	if len(files["trx"]) > 0 {
		scanArgs = append(scanArgs, `-D sonar.cs.vstest.reportsPaths=`+strings.Join(files["trx"], ","))
	}

	// module specific parameters
	var sourceInclusion []string
	var sourceExclusions = []string{"**/.git/**"}
	var testInclusion []string
	var testExclusions []string
	for _, module := range d.Modules {
		if module.BuildSystem == string(analyzerapi.BuildSystemGradle) || module.BuildSystem == string(analyzerapi.BuildSystemMaven) {
			sourceInclusion = append(sourceInclusion, "**/src/main/java/**", "**/src/main/kotlin/**")
			testInclusion = append(testInclusion, "**/src/test/java/**", "**/src/test/kotlin/**")
			scanArgs = append(scanArgs, `-D sonar.java.binaries=.`)
			scanArgs = append(scanArgs, `-D sonar.java.test.binaries=.`)

			// sonar.java.checkstyle.reportPaths
			// sonar.java.pmd.reportPaths
			// sonar.java.spotbugs.reportPaths

			/*
				if module.BuildSystem == analyzerapi.BuildSystemGradle {
					scanArgs = append(scanArgs, `-D sonar.java.binaries=`+actionsdk.JoinPath(ctx.Paths.Artifact, "**", "classes", "java", "main"))
					scanArgs = append(scanArgs, `-D sonar.java.test.binaries=`+actionsdk.JoinPath(ctx.Paths.Artifact, "**", "classes", "java", "test"))

					// TODO: figure sth. out for sonar.java.libraries and sonar.java.test.libraries
				}
			*/
		} else if module.BuildSystem == string(analyzerapi.BuildSystemGoMod) {
			sourceExclusions = append(sourceExclusions, "**/*_test.go", "**/vendor/**", "**/mocks/**", "**/testdata/*")
			testInclusion = append(testInclusion, "**/*_test.go")
			testExclusions = append(testExclusions, "**/vendor/**")
		}
	}
	if len(sourceInclusion) > 0 {
		scanArgs = append(scanArgs, `-D sonar.inclusions=`+strings.Join(sourceInclusion, ","))
	}
	if len(sourceExclusions) > 0 {
		scanArgs = append(scanArgs, `-D sonar.exclusions=`+strings.Join(sourceExclusions, ","))
	}
	if len(testInclusion) > 0 {
		scanArgs = append(scanArgs, `-D sonar.test.inclusions=`+strings.Join(testInclusion, ","))
	}
	if len(testExclusions) > 0 {
		scanArgs = append(scanArgs, `-D sonar.test.exclusions=`+strings.Join(testExclusions, ","))
	}

	// merge request
	if d.Env["NCI_PIPELINE_TRIGGER"] == "merge_request" {
		scanArgs = append(scanArgs, `-D sonar.pullrequest.key=`+d.Env["NCI_MERGE_REQUEST_ID"])

		if _, ok := d.Env["NCI_MERGE_REQUEST_SOURCE_BRANCH_NAME"]; ok {
			scanArgs = append(scanArgs, `-D sonar.pullrequest.branch=`+d.Env["NCI_MERGE_REQUEST_SOURCE_BRANCH_NAME"])
		}
		if _, ok := d.Env["NCI_MERGE_REQUEST_TARGET_BRANCH_NAME"]; ok {
			scanArgs = append(scanArgs, `-D sonar.pullrequest.base=`+d.Env["NCI_MERGE_REQUEST_TARGET_BRANCH_NAME"])
		}

		if d.Env["NCI_REPOSITORY_HOST_TYPE"] == "github" {
			scanArgs = append(scanArgs, `-D sonar.pullrequest.github.repository=`+d.Env["NCI_PROJECT_PATH"])
		}
	} else {
		scanArgs = append(scanArgs, fmt.Sprintf(`-D sonar.branch.name=%q`, d.Env["NCI_COMMIT_REF_NAME"]))
	}

	// execute
	_ = a.Sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "running sonar scan", Context: map[string]interface{}{"sonar_host": cfg.SonarHostURL, "sonar_organization": cfg.SonarOrganization, "sonar_project_key": cfg.SonarProjectKey}})
	scanResult, err := a.Sdk.ExecuteCommandV1(actionsdk.ExecuteCommandV1Request{
		Command: `sonar-scanner -X ` + strings.Join(scanArgs, " "),
		WorkDir: d.ProjectDir,
		Env: map[string]string{
			"SONAR_SCANNER_OPTS": strings.Join([]string{os.Getenv("CID_PROXY_JVM"), os.Getenv("SONAR_SCANNER_OPTS")}, " "),
			"SONAR_TOKEN":        cfg.SonarToken,
		},
	})
	if err != nil {
		return fmt.Errorf("failed to execute sonar-scanner: %w", err)
	} else if scanResult.Code != 0 {
		return fmt.Errorf("failed to execute sonar-scanner - code %d: %s", scanResult.Code, scanResult.Stderr)
	}

	return nil
}
