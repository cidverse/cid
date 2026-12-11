package builtinworkflow

import (
	"testing"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/checksum/checksumartifacts"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/sign/signartifacts"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/sign/sigstoresign"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/syft/syftsbom"
	"github.com/cidverse/cid/pkg/core/catalog"
	"github.com/cidverse/cid/pkg/core/rules"
	"github.com/cidverse/repoanalyzer/analyzerapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// workflowActionRules returns the rules of an action in the main workflow
func workflowActionRules(t *testing.T, actionID string) []catalog.WorkflowRule {
	t.Helper()
	for _, wf := range GetWorkflows() {
		if wf.Name != "main" {
			continue
		}
		for _, stage := range wf.Stages {
			for _, action := range stage.Actions {
				if action.ID == actionID {
					return action.Rules
				}
			}
		}
	}
	require.Failf(t, "action not found in main workflow", actionID)
	return nil
}

// workflowActionMatches evaluates the main workflow rules of an action for a workflow type and set of modules
func workflowActionMatches(t *testing.T, actionID string, workflowType string, modules []*analyzerapi.ProjectModule) bool {
	t.Helper()
	ctx := rules.GetProjectRuleContext(map[string]string{}, modules)
	ctx["CID_WORKFLOW_TYPE"] = workflowType
	return rules.AnyRuleMatches(workflowActionRules(t, actionID), ctx)
}

func TestChecksumOnlyRunsForBinaryBuildSystems(t *testing.T) {
	matches := func(workflowType string, modules []*analyzerapi.ProjectModule) bool {
		return workflowActionMatches(t, checksumartifacts.URI, workflowType, modules)
	}
	app := func(bs analyzerapi.ProjectBuildSystem) *analyzerapi.ProjectModule {
		return &analyzerapi.ProjectModule{BuildSystem: bs, Role: analyzerapi.ModuleRoleApplication}
	}
	lib := func(bs analyzerapi.ProjectBuildSystem) *analyzerapi.ProjectModule {
		return &analyzerapi.ProjectModule{BuildSystem: bs, Role: analyzerapi.ModuleRoleLibrary}
	}

	assert.True(t, matches("release", []*analyzerapi.ProjectModule{app("gomod")}))
	assert.True(t, matches("release", []*analyzerapi.ProjectModule{app("cargo")}))
	assert.True(t, matches("release", []*analyzerapi.ProjectModule{lib("maven"), app("gomod")}))
	// executable jars
	assert.True(t, matches("release", []*analyzerapi.ProjectModule{app("maven")}))
	assert.True(t, matches("release", []*analyzerapi.ProjectModule{app("gradle")}))
	// nothing to checksum without a binary producing application module
	assert.False(t, matches("release", nil))
	assert.False(t, matches("release", []*analyzerapi.ProjectModule{app("npm")}))
	assert.False(t, matches("release", []*analyzerapi.ProjectModule{lib("gomod"), lib("maven")}))
	assert.False(t, matches("release", []*analyzerapi.ProjectModule{lib("gomod"), app("npm")}))
	// release workflows only
	assert.False(t, matches("main", []*analyzerapi.ProjectModule{app("gomod")}))
}

func TestSignActionsRunForBinaryAndSBOMBuildSystems(t *testing.T) {
	for _, actionID := range []string{signartifacts.URI, sigstoresign.URI} {
		t.Run(actionID, func(t *testing.T) {
			matches := func(workflowType string, modules []*analyzerapi.ProjectModule) bool {
				return workflowActionMatches(t, actionID, workflowType, modules)
			}
			app := func(bs analyzerapi.ProjectBuildSystem) *analyzerapi.ProjectModule {
				return &analyzerapi.ProjectModule{BuildSystem: bs, Role: analyzerapi.ModuleRoleApplication}
			}

			assert.True(t, matches("release", []*analyzerapi.ProjectModule{app("gomod")}))
			assert.True(t, matches("release", []*analyzerapi.ProjectModule{app("cargo")}))
			// sboms (syft-sbom / build plugins) are signed too, libraries included
			assert.True(t, matches("release", []*analyzerapi.ProjectModule{app("maven")}))
			assert.True(t, matches("release", []*analyzerapi.ProjectModule{{BuildSystem: "gradle", Role: analyzerapi.ModuleRoleLibrary}}))
			assert.True(t, matches("release", []*analyzerapi.ProjectModule{app("npm")}))
			// nothing to sign
			assert.False(t, matches("release", nil))
			assert.False(t, matches("release", []*analyzerapi.ProjectModule{app("helm")}))
			assert.False(t, matches("release", []*analyzerapi.ProjectModule{{BuildSystem: "npm", Role: analyzerapi.ModuleRoleSite}}))
			// release workflows only
			assert.False(t, matches("main", []*analyzerapi.ProjectModule{app("gomod")}))
		})
	}
}

// TestSignCoversSyftBuildSystems: every module syft-sbom runs for in a release must also enable signing.
func TestSignCoversSyftBuildSystems(t *testing.T) {
	for _, bs := range syftsbom.BuildSystems {
		for _, role := range []analyzerapi.ModuleRole{analyzerapi.ModuleRoleApplication, analyzerapi.ModuleRoleLibrary, analyzerapi.ModuleRoleSite, analyzerapi.ModuleRoleTest} {
			module := &analyzerapi.ProjectModule{BuildSystem: analyzerapi.ProjectBuildSystem(bs), Role: role}
			syftRule := catalog.WorkflowRule{Type: catalog.WorkflowExpressionCEL, Expression: syftsbom.RuleExpression()}
			if !rules.EvaluateRule(syftRule, rules.GetModuleRuleContext(map[string]string{}, module)) {
				continue
			}
			for _, actionID := range []string{signartifacts.URI, sigstoresign.URI} {
				assert.True(t, workflowActionMatches(t, actionID, "release", []*analyzerapi.ProjectModule{module}), "%s: %s/%s", actionID, bs, role)
			}
		}
	}
}
