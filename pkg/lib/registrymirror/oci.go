package registrymirror

import "github.com/cidverse/cid/pkg/core/actionsdk"

const (
	// CIDOCIPrefix is the repository prefix of the cid oci artifacts in the catalog
	CIDOCIPrefix = "ghcr.io/cidverse"
	// GitLabCIDOCIPrefix is the copy of the cid oci artifacts in the gitlab.com registry
	GitLabCIDOCIPrefix = "registry.gitlab.com/cidverse/container-images"
)

// OCIPrefix returns the repository prefix to pull the cid oci artifacts from: the configured mirror, the
// gitlab.com registry in gitlab.com jobs (stays within the platform, CI_REGISTRY is allowed at runtime), ghcr.io otherwise
func OCIPrefix(mirrors map[string]actionsdk.RegistryMirror, env map[string]string) string {
	if m, ok := mirrors[actionsdk.RegistryCIDOCI]; ok {
		return ociRepositoryPrefix(m.URL)
	}
	if env["CI_SERVER_HOST"] == "gitlab.com" && env["CI_REGISTRY"] == "registry.gitlab.com" {
		return GitLabCIDOCIPrefix
	}
	return CIDOCIPrefix
}
