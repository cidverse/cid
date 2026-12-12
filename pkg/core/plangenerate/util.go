package plangenerate

import (
	"log/slog"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/cidverse/cid/pkg/core/actionsdk"

	"github.com/cidverse/cid/pkg/app/appcommon"
	"github.com/cidverse/cid/pkg/util"
	"github.com/cidverse/go-vcsapp/pkg/platform/api"

	"github.com/cidverse/cid/pkg/core/catalog"
	"github.com/cidverse/cid/pkg/core/rules"
	"github.com/cidverse/repoanalyzer/analyzerapi"
)

// selectWorkflow returns the best matching workflow based on the rules
func selectWorkflow(context PlanContext, ruleContext map[string]interface{}) (catalog.Workflow, error) {
	for _, workflow := range context.Registry.Workflows {
		if !rules.AnyRuleMatches(workflow.Rules, ruleContext) {
			continue
		}

		return workflow, nil
	}

	return catalog.Workflow{}, ErrNoSuitableWorkflowFound
}

func getWorkflowActions(workflow catalog.Workflow, ruleContext map[string]interface{}) ([]catalog.WorkflowAction, error) {
	var actions []catalog.WorkflowAction

	for _, stage := range workflow.Stages {
		if !rules.AnyRuleMatches(stage.Rules, ruleContext) {
			continue
		}

		for _, action := range stage.Actions {
			action.Stage = stage.Name
			actions = append(actions, action)
		}
	}

	return actions, nil
}

func isReservedVariable(name string) bool {
	if strings.HasPrefix(name, "NCI_") {
		return true
	}

	return slices.Contains(rules.ReservedVariables, name)
}

func projectEnv(env map[string]string, vars []api.CIVariable) map[string]string {
	result := util.CloneMap(env)

	for _, v := range vars {
		if isReservedVariable(v.Name) {
			continue
		}

		if v.IsSecret {
			result[v.Name] = "***"
		} else {
			result[v.Name] = v.Value
		}
	}

	return result
}

func projectEnvironmentEnv(env map[string]string, vars []api.CIVariable, environment appcommon.VCSEnvironment) map[string]string {
	result := util.CloneMap(env)

	for _, v := range vars {
		if isReservedVariable(v.Name) {
			continue
		}

		if v.IsSecret {
			result[v.Name] = "***"
		} else {
			result[v.Name] = v.Value
		}
	}

	for _, v := range environment.Vars {
		if isReservedVariable(v.Name) {
			continue
		}

		if v.IsSecret {
			result[v.Name] = "***"
		} else {
			result[v.Name] = v.Value
		}
	}

	return result
}

// moduleRepositoryNetworkHosts returns the network endpoints of the external repositories a module pulls artifacts from
func moduleRepositoryNetworkHosts(module *analyzerapi.ProjectModule) StepAccessNetwork {
	var result StepAccessNetwork
	for _, repository := range module.Repositories {
		if endpoint := repository.HostAndPort(); endpoint != "" {
			result = append(result, endpoint)
		}
	}
	return result
}

// envNetworkHosts returns the host:port of every NetworkURL variable.
func envNetworkHosts(action string, environment []actionsdk.ActionAccessEnv, env map[string]string) StepAccessNetwork {
	var result StepAccessNetwork
	for _, e := range environment {
		if !e.NetworkURL || e.Pattern {
			continue
		}
		value := env[e.Name]
		if variablePlaceholder.MatchString(value) {
			slog.With("action", action).With("variable", e.Name).Warn("variable references in network urls are not supported yet, the host is not added to the network allow list")
			continue
		}
		if endpoint := urlHostAndPort(value); endpoint != "" {
			result = append(result, endpoint)
		}
	}
	return result
}

// githubPackagesSuffix is the host suffix of the GitHub Packages registries (maven.pkg.github.com, npm.pkg.github.com, ...)
const githubPackagesSuffix = ".pkg.github.com"

// withGitHubPackages adds the packages resource (packages: write for the job token) when a NetworkURL variable points to GitHub Packages.
func withGitHubPackages(resources []actionsdk.ActionAccessResource, environment []actionsdk.ActionAccessEnv, env map[string]string) []actionsdk.ActionAccessResource {
	if slices.Contains(resources, actionsdk.ResourcePackages) {
		return resources
	}
	for _, e := range environment {
		if !e.NetworkURL || e.Pattern {
			continue
		}
		host, _, err := net.SplitHostPort(urlHostAndPort(env[e.Name]))
		if err == nil && strings.HasSuffix(strings.ToLower(host), githubPackagesSuffix) {
			return append(slices.Clone(resources), actionsdk.ResourcePackages)
		}
	}
	return resources
}

// variablePlaceholder matches variable references (`$VAR`, `${VAR}`) that are only expanded by the CI system at runtime.
var variablePlaceholder = regexp.MustCompile(`\$(\{[A-Za-z_][A-Za-z0-9_]*\}|[A-Za-z_][A-Za-z0-9_]*)`)

// urlHostAndPort returns host:port of an http(s) URL. Hosts with unresolved placeholders (e.g. `https://${HOST}/`) are skipped.
func urlHostAndPort(value string) string {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || !validHostname(u.Hostname()) {
		return ""
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"https": "443", "http": "80"}[u.Scheme]
	}
	if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
		return ""
	}
	return net.JoinHostPort(u.Hostname(), port)
}

var hostnamePattern = regexp.MustCompile(`^(?i:[a-z0-9]([a-z0-9-]*[a-z0-9])?)(\.(?i:[a-z0-9]([a-z0-9-]*[a-z0-9])?))*$`)

func validHostname(host string) bool {
	return net.ParseIP(host) != nil || (len(host) <= 253 && hostnamePattern.MatchString(host))
}
