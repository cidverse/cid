package plangenerate

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/go-vcsapp/pkg/platform/api"

	"github.com/cidverse/cid/pkg/app/appcommon"
	"github.com/cidverse/cid/pkg/common/executable"
	"github.com/cidverse/cid/pkg/core/catalog"
	"github.com/cidverse/cid/pkg/lib/registrymirror"
	"github.com/cidverse/repoanalyzer/analyzerapi"
	"github.com/gosimple/slug"
)

var (
	ErrNoSuitableWorkflowFound = errors.New("no suitable workflow found")
)

type Plan struct {
	Name              string                  `json:"name"`
	Stages            []string                `json:"stages"`
	Steps             []Step                  `json:"steps"`
	PinnedExecutables []executable.Executable `json:"pinned-executables,omitempty"`
}

type Stage struct {
	Name  string   `json:"name"`
	Steps []Step   `json:"steps,omitempty"`
	Needs []string `json:"needs,omitempty"`
}

type Step struct {
	ID                 string                 `json:"id"`
	Name               string                 `json:"name"`
	Slug               string                 `json:"slug"`
	Stage              string                 `json:"stage"`
	Scope              actionsdk.ActionScope  `json:"scope"`
	Action             string                 `json:"action"`
	Module             string                 `json:"module,omitempty"`
	ModuleDir          string                 `json:"module-dir,omitempty"`             // Directory of the module, if applicable
	RunAfter           []string               `json:"run-after,omitempty"`              // List of steps that need to be completed before this step starts (by slug)
	RunAfterByName     []string               `json:"run-after-by-name,omitempty"`      // List of steps that need to be completed before this step starts (by name)
	RunIfChanged       []string               `json:"run-if-changed,omitempty"`         // List of files that trigger this step if changed
	UsesOutputOf       []string               `json:"uses-output-of,omitempty"`         // List of steps whose outputs need to be downloaded (by slug)
	UsesOutputOfByName []string               `json:"uses-output-of-by-name,omitempty"` // List of steps whose outputs need to be downloaded (by name)
	Environment        string                 `json:"environment,omitempty"`
	Access             StepAccess             `json:"access,omitempty"`
	Inputs             actionsdk.ActionInput  `json:"inputs,omitempty"`
	Outputs            actionsdk.ActionOutput `json:"outputs,omitempty"`
	Order              int                    `json:"order"` // Topological order
	Config             interface{}            `json:"config,omitempty"`

	Mirrors map[string]actionsdk.RegistryMirror `json:"mirrors,omitempty"`
}

func (s *Step) HasOutputWithTypeAndFormat(artifactType string, artifactFormat string) bool {
	for _, artifact := range s.Outputs.Artifacts {
		if artifact.Type == artifactType && artifact.Format == artifactFormat {
			return true
		}
	}

	return false
}

// HasResource checks if the step may access the given resource (e.g. pages)
func (s *Step) HasResource(resource string) bool {
	return slices.Contains(s.Access.Resources, actionsdk.ActionAccessResource(resource))
}

func buildStep(catalogAction catalog.Action, action catalog.WorkflowAction, id int, name string, moduleRef *analyzerapi.ProjectModule, environment string, env map[string]string, executableConstraints []actionsdk.ActionAccessExecutable, mirrors map[string]actionsdk.RegistryMirror) Step {
	moduleName := ""
	moduleDir := ""
	access := NewStepAccess(catalogAction.Metadata.Access)
	access.Executables = executableConstraints

	// registry mirrors, their credentials are passed to the job
	network, stepMirrors := registrymirror.ApplyNetwork(catalogAction.Metadata.Access.Network, mirrors)
	// executables may run as cid container images, their pull access is part of the global allow list
	if m, ok := mirrors[actionsdk.RegistryCIDOCI]; ok && len(executableConstraints) > 0 {
		if stepMirrors == nil {
			stepMirrors = make(map[string]actionsdk.RegistryMirror)
		}
		stepMirrors[actionsdk.RegistryCIDOCI] = m
	}
	access.Network = NetworkHosts(network)
	for _, variable := range registrymirror.CredentialVariables(stepMirrors) {
		if !slices.ContainsFunc(access.Environment, func(e StepAccessEnv) bool { return e.Name == variable }) {
			access.Environment = append(access.Environment, StepAccessEnv{Name: variable, Secret: true})
		}
	}
	access.Network = MergeNetworkHosts(access.Network, envNetworkHosts(catalogAction.Metadata.Name, catalogAction.Metadata.Access.Environment, env))
	access.Resources = withGitHubPackages(access.Resources, catalogAction.Metadata.Access.Environment, env)
	if moduleRef != nil {
		moduleName = moduleRef.ID

		rel, err := filepath.Rel(moduleRef.RootDirectory, moduleRef.Directory)
		if err != nil {
			moduleDir = moduleRef.Directory
		} else {
			moduleDir = rel
		}

		name = fmt.Sprintf("%s [%s]", name, moduleRef.Name)
		// module repositories on mirrored hosts are replaced too
		moduleHosts := RemoveNetworkHosts(moduleRepositoryNetworkHosts(moduleRef), registrymirror.ReplacedHosts(catalogAction.Metadata.Access.Network, mirrors))
		access.Network = MergeNetworkHosts(access.Network, moduleHosts)
	}
	if environment != "" {
		name = fmt.Sprintf("%s (%s)", name, environment)
	}

	return Step{
		ID:           strconv.Itoa(id),
		Name:         name,
		Slug:         slug.Make(name),
		Stage:        action.Stage,
		Scope:        catalogAction.Metadata.Scope,
		Module:       moduleName,
		ModuleDir:    moduleDir,
		Action:       catalogAction.URI,
		RunAfter:     []string{},
		RunIfChanged: catalogAction.Metadata.RunIfChanged,
		Environment:  environment,
		Access:       access,
		Inputs:       catalogAction.Metadata.Input,
		Outputs:      catalogAction.Metadata.Output,
		Order:        1,
		Config:       action.Config,
		Mirrors:      stepMirrors,
	}
}

type StepMetadata struct {
	ExecutableConstraints map[string]string `json:"executable-constraints,omitempty"`
}

type PlanContext struct {
	ProjectDir          string
	Environment         map[string]string
	Stages              []string
	VCSVariables        []api.CIVariable
	VCSEnvironments     map[string]appcommon.VCSEnvironment // environments the rules fan out to
	NamedEnvironments   map[string]appcommon.VCSEnvironment
	WorkflowEnvironment string
	Registry            catalog.Config
	Modules             []*analyzerapi.ProjectModule
	Mirrors             map[string]actionsdk.RegistryMirror
}
