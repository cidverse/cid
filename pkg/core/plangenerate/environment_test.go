package plangenerate

import (
	"testing"

	"github.com/cidverse/cid/pkg/app/appcommon"
	"github.com/cidverse/go-vcsapp/pkg/platform/api"
	"github.com/cidverse/repoanalyzer/analyzerapi"
	"github.com/stretchr/testify/assert"
)

func TestBaseEnvironmentWorkflow(t *testing.T) {
	release := appcommon.VCSEnvironment{
		Env:  api.CIEnvironment{Name: "release"},
		Vars: []api.CIVariable{{Name: "GPG_PRIVATE_KEY", IsSecret: true}, {Name: "KUBECONFIG_PROD_BASE64", IsSecret: true}},
	}
	c := PlanContext{WorkflowEnvironment: "release", NamedEnvironments: map[string]appcommon.VCSEnvironment{"release": release}}

	// rules see the environment's secrets as ***
	env := c.baseEnvironment(nil, "publish")
	assert.Equal(t, "***", env.stepEnv(map[string]string{}, nil)["GPG_PRIVATE_KEY"])

	// only steps that use its variables run in it
	signing := Step{Access: StepAccess{Environment: []StepAccessEnv{{Name: "GPG_PRIVATE_KEY", Secret: true}}}}
	env.bind(&signing)
	assert.Equal(t, "release", signing.Environment)

	pattern := Step{Access: StepAccess{Environment: []StepAccessEnv{{Name: "KUBECONFIG_.*_BASE64", Pattern: true}}}}
	env.bind(&pattern)
	assert.Equal(t, "release", pattern.Environment)

	other := Step{Access: StepAccess{Environment: []StepAccessEnv{{Name: "SONAR_TOKEN", Secret: true}}}}
	env.bind(&other)
	assert.Empty(t, other.Environment)
}

func TestBaseEnvironmentMissingWorkflowEnvironment(t *testing.T) {
	c := PlanContext{WorkflowEnvironment: "release"}
	assert.Nil(t, c.baseEnvironment(nil, "publish"))

	step := Step{Access: StepAccess{Environment: []StepAccessEnv{{Name: "GPG_PRIVATE_KEY", Secret: true}}}}
	c.baseEnvironment(nil, "publish").bind(&step)
	assert.Empty(t, step.Environment)
}

func TestBaseEnvironmentDeployment(t *testing.T) {
	prod := appcommon.VCSEnvironment{Env: api.CIEnvironment{Name: "prod"}, Vars: []api.CIVariable{{Name: "DEPLOYMENT_NAMESPACE", Value: "shop"}}}
	c := PlanContext{WorkflowEnvironment: "release", NamedEnvironments: map[string]appcommon.VCSEnvironment{"prod": prod}}

	// deploy steps use the exact environment name of the module, also when it doesn't exist yet
	for name, wantVars := range map[string]string{"prod": "shop", "dev": ""} {
		module := &analyzerapi.ProjectModule{DeploymentEnvironment: name}
		env := c.baseEnvironment(module, "deploy")
		assert.Equal(t, wantVars, env.stepEnv(map[string]string{}, nil)["DEPLOYMENT_NAMESPACE"])

		step := Step{}
		env.bind(&step)
		assert.Equal(t, name, step.Environment)
	}

	// other stages of a deployment module fall back to the workflow environment
	assert.Nil(t, c.baseEnvironment(&analyzerapi.ProjectModule{DeploymentEnvironment: "prod"}, "lint"))
}
