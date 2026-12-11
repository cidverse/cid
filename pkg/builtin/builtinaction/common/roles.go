package common

import (
	"fmt"
	"strings"

	"github.com/cidverse/repoanalyzer/analyzerapi"
)

// BinaryRoles are the module roles that produce binaries
var BinaryRoles = []string{string(analyzerapi.ModuleRoleApplication)}

// SBOMRoles are the module roles that get an SBOM (no sites or test suites)
var SBOMRoles = []string{string(analyzerapi.ModuleRoleApplication), string(analyzerapi.ModuleRoleLibrary)}

// ModuleRoleExpression selects modules with one of the given roles (MODULE_ROLE)
func ModuleRoleExpression(roles []string) string {
	return fmt.Sprintf(`MODULE_ROLE in ["%s"]`, strings.Join(roles, `", "`))
}

// ProjectBuildSystemRoleExpression selects projects with a module of one of the build systems and one of the roles (PROJECT_BUILD_SYSTEM_ROLES)
func ProjectBuildSystemRoleExpression(buildSystems []string, roles []string) string {
	var pairs []string
	for _, bs := range buildSystems {
		for _, role := range roles {
			pairs = append(pairs, bs+":"+role)
		}
	}
	return fmt.Sprintf(`PROJECT_BUILD_SYSTEM_ROLES.exists(m, m in ["%s"])`, strings.Join(pairs, `", "`))
}
