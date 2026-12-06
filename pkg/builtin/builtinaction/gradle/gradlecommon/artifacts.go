package gradlecommon

import "github.com/cidverse/cid/pkg/builtin/builtinaction/common"

// JavaArtifactDiscovery lists where Gradle writes jars and Maven Central Portal bundles. Jars are checked in the module
// and every submodule (subproject) directory, bundles only in the module (root project) directory: the root bundle of a
// multi-project build contains the publications of every subproject, the subproject bundles are ignored.
var JavaArtifactDiscovery = common.JavaArtifactDiscovery{
	JarDirs:        []string{"build/libs"},
	BundleDirs:     []string{"build/distributions"},
	BundleSuffixes: []string{".bundle.zip"}, // <project>-<version>.bundle.zip
	BundleRootOnly: true,
}
