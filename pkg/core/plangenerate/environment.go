package plangenerate

import (
	"regexp"

	"github.com/cidverse/cid/pkg/app/appcommon"
	"github.com/cidverse/go-vcsapp/pkg/platform/api"
	"github.com/cidverse/repoanalyzer/analyzerapi"
)

// stepEnvironment is the environment a step runs in when its rules match without the per-environment fan-out
type stepEnvironment struct {
	env    appcommon.VCSEnvironment
	always bool // deployment environments bind every step, the workflow environment only steps that use its variables
}

// baseEnvironment returns the deployment environment of a deploy step or else the workflow environment, nil if there is none
func (c PlanContext) baseEnvironment(module *analyzerapi.ProjectModule, stage string) *stepEnvironment {
	if module != nil && module.DeploymentEnvironment != "" && stage == "deploy" {
		env, ok := c.NamedEnvironments[module.DeploymentEnvironment]
		if !ok {
			env = appcommon.VCSEnvironment{Env: api.CIEnvironment{Name: module.DeploymentEnvironment}}
		}
		return &stepEnvironment{env: env, always: true}
	}

	// only an existing workflow environment, the platforms would create a missing one without protection rules
	if env, ok := c.NamedEnvironments[c.WorkflowEnvironment]; ok && c.WorkflowEnvironment != "" {
		return &stepEnvironment{env: env}
	}

	return nil
}

// stepEnv returns the plan-time env of a step: project variables, overridden by the variables of the base environment
func (e *stepEnvironment) stepEnv(env map[string]string, vars []api.CIVariable) map[string]string {
	if e == nil {
		return projectEnv(env, vars)
	}
	return projectEnvironmentEnv(env, vars, e.env)
}

// bind sets the environment of the step if it runs in it
func (e *stepEnvironment) bind(step *Step) {
	if e != nil && (e.always || usesVariables(step.Access.Environment, e.env.Vars)) {
		step.Environment = e.env.Env.Name
	}
}

// usesVariables reports whether the step may access one of the variables
func usesVariables(access []StepAccessEnv, vars []api.CIVariable) bool {
	for _, a := range access {
		for _, v := range vars {
			if a.Name == v.Name || (a.Pattern && regexp.MustCompile(a.Name).MatchString(v.Name)) {
				return true
			}
		}
	}
	return false
}
