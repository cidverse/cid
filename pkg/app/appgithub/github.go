package appgithub

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/cidverse/cid/pkg/app/appcommon"
	"github.com/cidverse/cid/pkg/app/appconfig"
	"github.com/cidverse/cid/pkg/app/appmergerequest"
	"github.com/cidverse/cid/pkg/app/apptask"
	"github.com/cidverse/cid/pkg/app/apptemplate"
	"github.com/cidverse/cid/pkg/constants"
	"github.com/cidverse/cid/pkg/context"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/go-vcsapp/pkg/task/simpletask"
	"github.com/cidverse/go-vcsapp/pkg/task/taskcommon"
	"github.com/gosimple/slug"
	"go.yaml.in/yaml/v4"
)

// TaskOptions controls GitHubWorkflowTask.
type TaskOptions struct {
	// DryRun only returns the rendered files (no commit, push or pull request).
	DryRun bool
	// AutoMergeAfter enables auto-merging cid's pull request once it is this old (0 disables), see appmergerequest.AutoMerge.
	// Repository variables override it.
	AutoMergeAfter time.Duration
	// Mirrors replace upstream package registries (operator settings).
	Mirrors map[string]actionsdk.RegistryMirror
}

// GitHubWorkflowTask generates a project-specific GitHub workflow file and creates a pull request.
//
// Links of interest:
// https://github.com/actions/runner-images/blob/main/images/ubuntu/Ubuntu2404-Readme.md?plain=1 for runner preinstalled software
func GitHubWorkflowTask(taskContext taskcommon.TaskContext, opts TaskOptions) (apptask.WorkflowTaskResult, error) {
	helper := simpletask.New(taskContext)
	workflowState := appconfig.NewWorkflowState()
	renderedFiles := make(map[string]string)
	stateFile := filepath.Join(taskContext.Directory, ".cid", "state-github.json")

	// read config
	conf := appconfig.Config{
		Version:          constants.Version,
		VersionHash:      constants.BinaryHash,
		JobTimeout:       20,
		EgressPolicy:     "block",
		ContainerRuntime: "podman",
		Workflows:        appconfig.DefaultWorkflowConfig(taskContext.Repository.DefaultBranch, taskContext.Repository.Branches),
	}
	content, err := taskContext.Platform.FileContent(taskContext.Repository, taskContext.Repository.DefaultBranch, appcommon.ConfigFileName)
	if err == nil {
		err = yaml.Unmarshal([]byte(content), &conf)
		if err != nil {
			return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to parse config file: %w", err)
		}
	}
	conf.Mirrors = opts.Mirrors // operator settings, the repository's config file can't change them

	// clone repository
	slog.With("dir", taskContext.Directory).With("clone-uri", taskContext.Repository.CloneSSH).Debug("cloning repository")
	err = helper.Clone()
	if err != nil {
		return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to clone repository: %w", err)
	}

	// create and checkout new branch
	branch := fmt.Sprintf("%s-%s", appcommon.BranchName, conf.Version)
	err = helper.CreateBranch(branch)
	if err != nil {
		return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to create branch: %w", err)
	}

	// app context
	cid, err := context.NewIsolatedAppContextFromDir(taskContext.Directory)
	if err != nil {
		return apptask.WorkflowTaskResult{}, err
	}

	// vars
	vars, err := taskContext.Platform.Variables(taskContext.Repository)
	if err != nil {
		return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to get variables: %w", err)
	}

	// env
	envs, err := taskContext.Platform.Environments(taskContext.Repository)
	if err != nil {
		return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to get environments: %w", err)
	}
	environments := make(map[string]appcommon.VCSEnvironment, len(envs))
	for _, e := range envs {
		// fetch environment variables
		envVars, err := taskContext.Platform.EnvironmentVariables(taskContext.Repository, e.Name)
		if err != nil {
			return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to get environment variables: %w", err)
		}

		environments[e.Name] = appcommon.VCSEnvironment{
			Env:  e,
			Vars: envVars,
		}
	}

	// workflows
	if conf.Workflows != nil {
		for pair := conf.Workflows.Newest(); pair != nil; pair = pair.Prev() {
			wfKey := pair.Key
			wfConfig := pair.Value
			slog.With("workflow", wfKey).Debug("generating workflow file")

			filteredEnvs, wfErr := appcommon.FilterVCSEnvironments(environments, wfConfig.EnvironmentPattern)
			if wfErr != nil {
				return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to filter workflow environments [%s]: %w", wfKey, wfErr)
			}

			workflowTemplateData, wfErr := appconfig.GenerateWorkflowData(cid, taskContext, conf, wfKey, wfConfig, vars, filteredEnvs, githubWorkflowDependencies, githubNetworkAllowList)
			if wfErr != nil {
				return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to generate workflow template [%s]: %w", wfKey, wfErr)
			}

			workflowFile := fmt.Sprintf(".github/workflows/cid-%s.yml", slug.Make(wfKey))
			wfResult, wfErr := renderWorkflow(&workflowTemplateData, "wf-main.gohtml", filepath.Join(taskContext.Directory, workflowFile))
			if wfErr != nil {
				return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to render workflow [%s]: %w", wfKey, wfErr)
			}
			renderedFiles[workflowFile] = wfResult.WorkflowContent

			workflowState.Workflows.Set(wfKey, &workflowTemplateData)
		}
	}

	// support files
	err = apptemplate.RenderFile("install.gohtml", apptemplate.NewTemplateData(conf), filepath.Join(taskContext.Directory, ".cid", "scripts", "install.sh"))
	if err != nil {
		return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to render install script: %w", err)
	}

	// dry run: return the rendered files without committing
	if opts.DryRun {
		stateJson, err := appconfig.WorkflowStateJSON(workflowState)
		if err != nil {
			return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to marshal workflow state to JSON: %w", err)
		}
		renderedFiles[".cid/state-github.json"] = stateJson

		slog.Info("Dry run mode enabled, skipping commit and pull request creation.")
		return apptask.WorkflowTaskResult{WorkflowState: workflowState, WorkflowContent: renderedFiles}, nil
	}

	// write workflow state
	previousState, _ := appconfig.ReadWorkflowState(stateFile)
	err = appconfig.WriteWorkflowState(workflowState, stateFile)
	if err != nil {
		return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to write workflow state: %w", err)
	}

	// description
	title, description, err := appmergerequest.TitleAndDescription(conf.Version, *workflowState, previousState, mergeRequestFooter)
	if err != nil {
		return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to get merge request description: %w", err)
	}

	// hash workflow
	workflowHash, err := workflowState.Hash()
	if err != nil {
		return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to hash workflow contents: %w", err)
	}

	// clear old workflow files - TODO: remove once all cidverse repos have migrated
	_ = os.Remove(filepath.Join(taskContext.Directory, ".github", "workflows", "cid.yml"))
	_ = os.Remove(filepath.Join(taskContext.Directory, ".github", "workflows", "cid-pullrequest.yml"))
	_ = os.Remove(filepath.Join(taskContext.Directory, ".github", "workflows", "cid-ossf.yml"))

	// merge the pull request of a previous run if enabled and it matches this render, nothing left to push then
	if apptask.AutoMergeBeforePush(taskContext, branch, opts.AutoMergeAfter, vars) {
		return apptask.WorkflowTaskResult{WorkflowState: workflowState, WorkflowContent: renderedFiles}, nil
	}

	// commit push and create or update merge request
	err = helper.CommitPushAndMergeRequest(title, title, description, fmt.Sprintf("%s-%s", appcommon.MergeRequestId, workflowHash))
	if err != nil {
		return apptask.WorkflowTaskResult{}, fmt.Errorf("failed to commit push and create or update merge request: %w", err)
	}

	return apptask.WorkflowTaskResult{WorkflowState: workflowState, WorkflowContent: renderedFiles}, nil
}
