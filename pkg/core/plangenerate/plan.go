package plangenerate

import (
	"fmt"
	"log/slog"

	"github.com/cidverse/cid/pkg/app/appcommon"
	actionApi "github.com/cidverse/cid/pkg/common/api"
	"github.com/cidverse/cid/pkg/common/executable"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/core/catalog"
	"github.com/cidverse/cid/pkg/core/rules"
	"github.com/cidverse/cid/pkg/util"
	"github.com/cidverse/go-ptr"
	"github.com/cidverse/go-vcsapp/pkg/platform/api"
	"github.com/cidverse/go-vcsapp/pkg/vcsapp"
	"github.com/cidverse/repoanalyzer/analyzerapi"
	"github.com/rs/zerolog/log"
)

type GeneratePlanRequest struct {
	Modules             []*analyzerapi.ProjectModule        `json:"modules"`
	Registry            catalog.Config                      `json:"registry"`
	ProjectDir          string                              `json:"project_dir"`
	Env                 map[string]string                   `json:"env"`
	Executables         []executable.Executable             `json:"executables"`
	PinVersions         bool                                `json:"pin_versions"`
	Variables           []api.CIVariable                    `json:"variables"`
	Environments        map[string]appcommon.VCSEnvironment `json:"environments"` // environments the rules fan out to
	NamedEnvironments   map[string]appcommon.VCSEnvironment `json:"named_environments,omitempty"`
	WorkflowEnvironment string                              `json:"workflow_environment,omitempty"` // environment of the steps that use its variables, e.g. release
	WorkflowType        string                              `json:"workflow_type"`
	// Mirrors replace upstream package registries (operator settings), see registrymirror.ApplyNetwork
	Mirrors map[string]actionsdk.RegistryMirror `json:"mirrors,omitempty"`
}

func GeneratePlan(request GeneratePlanRequest) (Plan, error) {
	planContext := PlanContext{
		ProjectDir:      request.ProjectDir,
		Registry:        request.Registry,
		Environment:     request.Env,
		Stages:          []string{"build", "test", "lint", "scan", "package", "publish", "deploy"},
		VCSVariables:    request.Variables,
		VCSEnvironments: request.Environments,
		Modules:         request.Modules,
		Mirrors:         request.Mirrors,
	}
	ruleContext := rules.GetRuleContext(request.Env)
	ruleContext["CID_WORKFLOW_TYPE"] = request.WorkflowType

	// lookup environment info via api - TODO: move to a separate function
	if request.Environments == nil {
		var platform api.Platform

		if request.Env["NCI_REPOSITORY_HOST_SERVER"] == "github.com" && request.Env["NCI_REPOSITORY_HOST_TYPE"] == "github" { // github
			ghToken := request.Env["GH_TOKEN"]
			if ghToken != "" {
				p, err := vcsapp.NewPlatform(vcsapp.PlatformConfig{
					GitHubUsername: "oauth2",
					GitHubToken:    ghToken,
				})
				if err != nil {
					return Plan{}, err
				}

				platform = p
			}
		} else if request.Env["NCI_REPOSITORY_HOST_TYPE"] == "gitlab" { // gitlab
			ciJobToken := request.Env["CI_JOB_TOKEN"]
			if ciJobToken != "" {
				p, err := vcsapp.NewPlatform(vcsapp.PlatformConfig{
					GitLabServer:      request.Env["NCI_REPOSITORY_HOST_SERVER"],
					GitLabAccessToken: ciJobToken,
				})
				if err != nil {
					return Plan{}, err
				}

				platform = p
			}
		}
		if platform != nil {
			repo, err := platform.FindRepository(request.Env["NCI_PROJECT_PATH"])
			if err != nil {
				return Plan{}, err
			}

			envs, err := platform.Environments(repo)
			if err != nil {
				return Plan{}, fmt.Errorf("failed to get environments: %w", err)
			}

			environments := make(map[string]appcommon.VCSEnvironment, len(envs))
			for _, e := range envs {
				// fetch environment variables
				vars, err := platform.EnvironmentVariables(repo, e.Name)
				if err != nil {
					return Plan{}, fmt.Errorf("failed to get environment variables: %w", err)
				}

				environments[e.Name] = appcommon.VCSEnvironment{
					Env:  e,
					Vars: vars,
				}
			}

			request.Environments = environments
		} else {
			slog.Debug("cannot enrich environments for plan generation")
		}
	}

	planContext.NamedEnvironments = request.NamedEnvironments
	if planContext.NamedEnvironments == nil {
		planContext.NamedEnvironments = request.Environments
	}
	planContext.WorkflowEnvironment = request.WorkflowEnvironment

	// select workflow
	workflow, err := selectWorkflow(planContext, ruleContext)
	if err != nil {
		return Plan{}, err
	}
	log.Debug().Str("workflow-name", workflow.Name).Msg("selected workflow")

	// collect all actions
	actions, err := getWorkflowActions(workflow, ruleContext)
	if err != nil {
		return Plan{}, err
	}
	log.Debug().Int("actions", len(actions)).Msg("workflow actions loaded")

	// generate plan
	steps, err := generateFlatExecutionPlan(planContext, actions, request.Executables, request.PinVersions, request.WorkflowType)
	if err != nil {
		return Plan{}, err
	}
	log.Debug().Int("steps", len(steps)).Msg("workflow steps generated")

	// determine dependencies
	steps = assignStepDependencies(steps, planContext)
	slog.With("step_len", len(steps)).Debug("assigned workflow step dependencies")
	for _, s := range steps {
		slog.With("module", s.Module).With("name", s.Name).With("slug", s.Slug).With("run_after", s.RunAfter).With("inputs_from", s.UsesOutputOf).Debug("workflow step")
	}

	// sort steps topologically
	steps, err = SortSteps(steps)
	if err != nil {
		return Plan{}, err
	}
	slog.With("step_len", len(steps)).Debug("sorted workflow steps topologically")

	stages := filterStages(steps, planContext.Stages)
	slog.With("stages", stages).With("steps_len", len(steps)).Debug("workflow plan finalized")
	return Plan{
		Name:   workflow.Name,
		Stages: stages,
		Steps:  steps,
	}, nil
}

func generateFlatExecutionPlan(context PlanContext, actions []catalog.WorkflowAction, executables []executable.Executable, pinVersions bool, workflowType string) ([]Step, error) {
	var steps []Step

	// create steps for each action, respecting dependencies
	for _, action := range actions {
		catalogActionPtr := context.Registry.FindAction(action.ID)
		if catalogActionPtr == nil {
			return nil, fmt.Errorf("action [%s] not found in registry", action.ID)
		}
		catalogAction := ptr.Value(catalogActionPtr)
		ctx := actionApi.GetActionContext(context.Modules, context.ProjectDir, context.Environment, catalogAction.Metadata.Access)

		// pin executable constraints
		var executableConstraints []actionsdk.ActionAccessExecutable
		var unfulfillableConstraints []actionsdk.ActionAccessExecutable
		for _, ex := range catalogAction.Metadata.Access.Executables {
			versionConstraint := ex.Constraint
			if versionConstraint == "" {
				versionConstraint = executable.AnyVersionConstraint
			}

			c := executable.SelectCandidate(executables, executable.CandidateFilter{
				Types:             nil,
				Executable:        ex.Name,
				VersionPreference: executable.PreferHighest,
				VersionConstraint: versionConstraint,
			})
			if c == nil {
				unfulfillableConstraints = append(unfulfillableConstraints, actionsdk.ActionAccessExecutable{Name: ex.Name, Constraint: versionConstraint})
			} else if pinVersions {
				// exact version constraints
				versionConstraint = fmt.Sprintf("= %s", ptr.Value(c).GetVersion())
			}

			executableConstraints = append(executableConstraints, actionsdk.ActionAccessExecutable{
				Name:       ex.Name,
				Constraint: versionConstraint,
			})
		}

		// create steps without stage grouping, but store the stage name
		stepCountBefore := len(steps)
		if catalogAction.Metadata.Scope == actionsdk.ActionScopeProject {
			baseEnv := context.baseEnvironment(nil, action.Stage)
			stepEnv := baseEnv.stepEnv(ctx.Env, context.VCSVariables)
			ruleContext := rules.GetProjectRuleContext(stepEnv, ctx.Modules)
			ruleContext["CID_WORKFLOW_TYPE"] = workflowType

			// check if the action rules match, if not check again for each environment
			if rules.AnyRuleMatches(catalogAction.Metadata.Rules, ruleContext) && rules.AnyRuleMatches(action.Rules, ruleContext) {
				step := buildStep(catalogAction, action, len(steps), catalogAction.Metadata.Name, nil, "", stepEnv, executableConstraints, context.Mirrors)
				baseEnv.bind(&step)
				steps = append(steps, step)
			} else {
				for _, env := range context.VCSEnvironments {
					envStepEnv := projectEnvironmentEnv(ctx.Env, context.VCSVariables, env)
					envRuleContext := rules.GetProjectRuleContext(envStepEnv, ctx.Modules)
					envRuleContext["CID_WORKFLOW_TYPE"] = workflowType
					if rules.AnyRuleMatches(catalogAction.Metadata.Rules, envRuleContext) && rules.AnyRuleMatches(action.Rules, envRuleContext) {
						steps = append(steps, buildStep(catalogAction, action, len(steps), catalogAction.Metadata.Name, nil, env.Env.Name, envStepEnv, executableConstraints, context.Mirrors))
					} else {
						log.Debug().Str("action", action.ID).Str("environment", env.Env.Name).Msg("action skipped by environment filter")
					}
				}
			}
		} else if catalogAction.Metadata.Scope == actionsdk.ActionScopeModule {
			for _, m := range ctx.Modules {
				moduleRef := ptr.Value(m)
				baseEnv := context.baseEnvironment(&moduleRef, action.Stage)
				stepEnv := baseEnv.stepEnv(ctx.Env, context.VCSVariables)
				ruleContext := rules.GetModuleRuleContext(stepEnv, &moduleRef)
				ruleContext["CID_WORKFLOW_TYPE"] = workflowType

				// check if the action rules match, if not check again for each environment
				if rules.AnyRuleMatches(catalogAction.Metadata.Rules, ruleContext) && rules.AnyRuleMatches(action.Rules, ruleContext) {
					step := buildStep(catalogAction, action, len(steps), catalogAction.Metadata.Name, &moduleRef, "", stepEnv, executableConstraints, context.Mirrors)
					baseEnv.bind(&step)
					steps = append(steps, step)
				} else {
					for _, env := range context.VCSEnvironments {
						envStepEnv := projectEnvironmentEnv(ctx.Env, context.VCSVariables, env)
						envRuleContext := rules.GetModuleRuleContext(envStepEnv, &moduleRef)
						envRuleContext["CID_WORKFLOW_TYPE"] = workflowType
						if rules.AnyRuleMatches(catalogAction.Metadata.Rules, envRuleContext) && rules.AnyRuleMatches(action.Rules, envRuleContext) {
							steps = append(steps, buildStep(catalogAction, action, len(steps), catalogAction.Metadata.Name, &moduleRef, env.Env.Name, envStepEnv, executableConstraints, context.Mirrors))
						} else {
							log.Debug().Str("action", action.ID).Str("environment", env.Env.Name).Msg("action skipped by environment filter")
						}
					}
				}
			}
		} else {
			return nil, fmt.Errorf("unsupported action scope [%s]: %s", catalogAction.URI, catalogAction.Metadata.Scope)
		}

		// warn only for actions that produced steps, other actions never run
		if len(steps) > stepCountBefore {
			for _, ex := range unfulfillableConstraints {
				slog.With("action", catalogAction.Metadata.Name).
					With("executable", ex.Name).
					With("constraint", ex.Constraint).
					With("candidate_len", len(executables)).
					Debug("no executable candidate fulfills the version constraint, the step will fail at runtime unless a matching executable is available there")
			}
		}
	}

	return steps, nil
}

func assignStepDependencies(steps []Step, context PlanContext) []Step {
	actionInstances := make(map[string][]string)   // Track instances of each action
	artifactProducers := make(map[string][]string) // Track artifact producers
	stepsByStage := make(map[string][]string)      // Track steps by stage
	stepSlugToName := make(map[string]string)      // Map step slugs to names

	// track action instances and artifact producers
	for _, step := range steps {
		stepsByStage[step.Stage] = append(stepsByStage[step.Stage], step.Slug)
		stepSlugToName[step.Slug] = step.Name

		catalogAction := ptr.Value(context.Registry.FindAction(step.Action))
		actionInstances[step.Action] = append(actionInstances[step.Action], step.Slug)

		for _, artifact := range catalogAction.Metadata.Output.Artifacts {
			artifactProducers[artifact.Key()] = append(artifactProducers[artifact.Key()], step.Slug)
		}
	}

	// create a mapping of stage names to their indices
	stageIndex := map[string]int{}
	for i, stage := range context.Stages {
		stageIndex[stage] = i
	}

	// assign dependencies
	for i, step := range steps {
		catalogAction := ptr.Value(context.Registry.FindAction(step.Action))
		var dependencies []string
		var usesOutputOf []string

		// add dependencies based on required artifacts
		for _, artifact := range catalogAction.Metadata.Input.Artifacts {
			for _, producer := range artifactProducers[artifact.Key()] {
				// an action can consume and produce the same artifact type (e.g. sbom-merge), it never depends on itself
				if producer == step.Slug {
					continue
				}
				dependencies = append(dependencies, producer)
				usesOutputOf = append(usesOutputOf, producer)
			}
		}

		// add dependencies based on explicit `RunAfter`
		for _, requiredAction := range step.RunAfter {
			if instances, exists := actionInstances[requiredAction]; exists {
				dependencies = append(dependencies, instances...)
				usesOutputOf = append(usesOutputOf, instances...)
			}
		}

		// Stage-based ordering (only for "late" stages)
		if shouldEnforceStageOrdering(step.Stage) {
			if currentStageIndex, exists := stageIndex[step.Stage]; exists {
				for j := 0; j < currentStageIndex; j++ {
					priorStage := context.Stages[j]
					dependencies = append(dependencies, stepsByStage[priorStage]...)
				}
			}
		}

		steps[i].RunAfter = util.CompactAndSort(dependencies)
		steps[i].RunAfterByName = slicesReplaceByLookup(steps[i].RunAfter, stepSlugToName)
		steps[i].UsesOutputOf = util.CompactAndSort(usesOutputOf)
		steps[i].UsesOutputOfByName = slicesReplaceByLookup(steps[i].UsesOutputOf, stepSlugToName)
	}

	return steps
}

// filterStages returns only the stages from desiredOrder that are actually used in the steps.
func filterStages(steps []Step, desiredOrder []string) []string {
	seen := map[string]bool{}
	for _, step := range steps {
		seen[step.Stage] = true
	}

	var filtered []string
	for _, stage := range desiredOrder {
		if seen[stage] {
			filtered = append(filtered, stage)
		}
	}
	return filtered
}

func slicesReplaceByLookup(slice []string, lookup map[string]string) []string {
	result := make([]string, len(slice))
	copy(result, slice)

	for i, v := range result {
		if replacement, ok := lookup[v]; ok {
			result[i] = replacement
		}
	}
	return result
}

func shouldEnforceStageOrdering(stage string) bool {
	switch stage {
	case "publish", "deploy":
		return true
	default:
		return false
	}
}
