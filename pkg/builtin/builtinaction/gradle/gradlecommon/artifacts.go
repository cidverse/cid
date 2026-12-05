package gradlecommon

import "github.com/cidverse/cid/pkg/builtin/builtinaction/common"

// JavaArtifactDiscovery lists where Gradle writes jars and Maven Central Portal bundles, checked in the module and every
// submodule (subproject) directory.
var JavaArtifactDiscovery = common.JavaArtifactDiscovery{
	JarDirs:        []string{"build/libs"},
	BundleDirs:     []string{"build/distributions"},
	BundleSuffixes: []string{".bundle.zip"}, // <project>-<version>.bundle.zip
}
