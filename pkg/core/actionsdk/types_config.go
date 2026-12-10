package actionsdk

// ProjectDependency defines model for ProjectDependency.
type ProjectDependency struct {
	Id      string `json:"id,omitempty"`
	Type    string `json:"type,omitempty"`
	Version string `json:"version,omitempty"`
	Scope   string `json:"scope,omitempty"`
}

// ProjectModule defines model for ProjectModule.
type ProjectModule struct {
	ProjectDir            string                   `json:"project_dir,omitempty"`            // ProjectDir project root directory
	ModuleDir             string                   `json:"module_dir,omitempty"`             // ModuleDir module root directory
	Discovery             []ProjectModuleDiscovery `json:"discovery,omitempty"`              // Discovery module detected based on
	Name                  string                   `json:"name,omitempty"`                   // Name module name
	Slug                  string                   `json:"slug,omitempty"`                   // Slug module name
	Type                  string                   `json:"type,omitempty"`                   // Type is the module type
	BuildSystem           string                   `json:"build_system,omitempty"`           // BuildSystem module name
	BuildSystemSyntax     string                   `json:"build_system_syntax,omitempty"`    // BuildSystemSyntax module name
	SpecificationType     string                   `json:"specification_type,omitempty"`     // SpecificationType is the type of the specification
	ConfigType            string                   `json:"config_type,omitempty"`            // ConfigType is the type of the configuration
	DeploymentSpec        string                   `json:"deployment_spec,omitempty"`        // DeploymentSpec is the kind of deployment specification
	DeploymentType        string                   `json:"deployment_type,omitempty"`        // DeploymentType is the type of the deployment
	DeploymentEnvironment string                   `json:"deployment_environment,omitempty"` // DeploymentEnvironment is the environment the deployment is for, e.g. staging, production, ...
	Language              map[string]string        `json:"language,omitempty"`               // Language module name
	Dependencies          []*ProjectDependency     `json:"dependencies,omitempty"`           // Dependencies module name
	Files                 []string                 `json:"files,omitempty"`                  // Files all files in the project directory
	Submodules            []*ProjectModule         `json:"submodules,omitempty"`             // Submodules submodules
}

func (module *ProjectModule) HasDependencyByTypeAndId(dependencyType string, dependencyId string) bool {
	if module.Dependencies == nil {
		return false
	}

	for _, dependency := range module.Dependencies {
		if dependency.Type == dependencyType && dependency.Id == dependencyId {
			return true
		}
	}

	return false
}

// ProjectModuleDiscovery contains info on the files used to discover the module
type ProjectModuleDiscovery struct {
	File string `json:"file"`
}

type ConfigV1Response struct {
	Debug        bool              `json:"debug,omitempty"`
	Log          map[string]string `json:"log,omitempty"`
	ProjectDir   string            `json:"project_dir,omitempty"`
	TempDir      string            `json:"temp_dir,omitempty"`
	ArtifactDir  string            `json:"artifact_dir,omitempty"`
	HostName     string            `json:"host_name,omitempty"`
	HostUserId   string            `json:"host_user_id,omitempty"`
	HostUserName string            `json:"host_user_name,omitempty"`
	HostGroupId  string            `json:"host_group_id,omitempty"`
	Config       string            `json:"config,omitempty"`

	Mirrors map[string]RegistryMirror `json:"mirrors,omitempty"`
}

type ProjectExecutionContextV1Response struct {
	ProjectDir string            `json:"project-dir"`
	Config     *ConfigV1Response `json:"config"`
	Env        map[string]string `json:"env"`
	Modules    []*ProjectModule  `json:"modules"`
	// InputTools are the tools that ran in the steps whose output this step consumes, see ModuleExecutionContextV1Response.
	InputTools []ExecutedTool `json:"input-tools,omitempty"`
}

type ModuleExecutionContextV1Response struct {
	ProjectDir string            `json:"project-dir"`
	Config     *ConfigV1Response `json:"config"`
	Env        map[string]string `json:"env"`
	Module     *ProjectModule
	Deployment *DeploymentV1Response
	// InputTools are the tools that ran in the steps whose output this step consumes and, transitively, the steps those
	// consumed (their audit logs): container actions and executables, not cid's builtin actions (part of cid itself).
	InputTools []ExecutedTool `json:"input-tools,omitempty"`
}

// ExecutedTool is a container action or executable that ran in a step, from the step's audit log.
type ExecutedTool struct {
	// Step is the slug of the step the tool ran in.
	Step string `json:"step"`
	// Type is `action` (container action) or `command` (executable).
	Type string `json:"type"`
	// Name is the action (`<repository>/<name>`) or executable name.
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	// URI is the digest-pinned identifier (e.g. `oci://<image>@sha256:<digest>`, `nix-store:/<path>`), empty for an
	// executable found on the host.
	URI string `json:"uri,omitempty"`
	// Reference is the human readable reference (e.g. the image tag), informational only.
	Reference string `json:"reference,omitempty"`
	// Digest is the content digest (`sha256:<hex>`) of a host executable, which has no pinned uri.
	Digest string `json:"digest,omitempty"`
}

type EnvironmentV1Response struct {
	Env map[string]string `json:"env"`
}

type DeploymentV1Response struct {
	DeploymentType        string            `json:"deployment_type"`
	DeploymentSpec        string            `json:"deployment_spec"`
	DeploymentEnvironment string            `json:"deployment_environment"`
	DeploymentFile        string            `json:"deployment_file"`
	Properties            map[string]string `json:"properties"`
}
