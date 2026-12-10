package actionsdk

// Registry types of ActionAccessNetwork.Registry
const (
	RegistryMaven         = "maven"                // maven repositories (maven, gradle), mirror of every remote repository
	RegistryGradlePlugins = "gradle-plugins"       // gradle plugin portal
	RegistryGradleDists   = "gradle-distributions" // gradle distributions of the wrapper (services.gradle.org/distributions/)
	RegistryNpm           = "npm"                  // npm registry (npm, yarn, pnpm)
	RegistryPyPI          = "pypi"                 // python package index, simple api (pip, uv)
	RegistryGo            = "go"                   // go module proxy (GOPROXY)
	RegistryGoSumDB       = "go-sumdb"             // go checksum database proxy (GOSUMDB)
	RegistryCargo         = "cargo"                // crates.io, sparse registry
	RegistryNuGet         = "nuget"                // nuget v3 feed
	RegistryTrivyDB       = "trivy-db"             // oci repository prefix of the trivy databases
	RegistryCID           = "cid"                  // cid releases, raw proxy of github.com/cidverse/cid/releases/download/
	RegistryCIDOCI        = "cid-oci"              // oci repository prefix of the cid oci artifacts (ghcr.io/cidverse), e.g. container images
)

// Registries are all registry types that support mirrors
var Registries = []string{
	RegistryMaven,
	RegistryGradlePlugins,
	RegistryGradleDists,
	RegistryNpm,
	RegistryPyPI,
	RegistryGo,
	RegistryGoSumDB,
	RegistryCargo,
	RegistryNuGet,
	RegistryTrivyDB,
	RegistryCID,
	RegistryCIDOCI,
}

// RegistryMirror is a mirror that replaces an upstream package registry
type RegistryMirror struct {
	URL         string                     `json:"url" yaml:"url"`
	Credentials *RegistryMirrorCredentials `json:"credentials,omitempty" yaml:"credentials,omitempty"`
}

// RegistryMirrorCredentials names the CI variables holding the credentials, never the values
type RegistryMirrorCredentials struct {
	Username string `json:"username,omitempty" yaml:"username,omitempty"` // variable holding the username, empty for token auth
	Password string `json:"password" yaml:"password"`                     // variable holding the password / token
}
