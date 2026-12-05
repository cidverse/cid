package mavencommon

import "github.com/cidverse/cid/pkg/builtin/builtinaction/common"

// JavaArtifactDiscovery lists where Maven writes jars and Maven Central Portal bundles, checked in the module and every
// submodule (reactor module) directory.
var JavaArtifactDiscovery = common.JavaArtifactDiscovery{
	JarDirs:        []string{"target"},
	BundleDirs:     []string{"target/central-publishing"}, // org.sonatype.central:central-publishing-maven-plugin
	BundleSuffixes: []string{"central-bundle.zip", ".bundle.zip"},
}
