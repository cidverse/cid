package gradlecommon

import "github.com/cidverse/cid/pkg/core/actionsdk"

var (
	NetworkJvm = []actionsdk.ActionAccessNetwork{
		{Host: "repo.maven.apache.org:443", Registry: actionsdk.RegistryMaven},
		{Host: "repo1.maven.org:443", Registry: actionsdk.RegistryMaven},
		{Host: "kotlinlang.org:443"},
	}

	NetworkGradle = []actionsdk.ActionAccessNetwork{
		{Host: "plugins.gradle.org:443", Registry: actionsdk.RegistryGradlePlugins},
		{Host: "plugins-artifacts.gradle.org:443", Registry: actionsdk.RegistryGradlePlugins},
		{Host: "services.gradle.org:443", Registry: actionsdk.RegistryGradleDists}, // wrapper download + checksum verification
		{Host: "downloads.gradle.org:443", Registry: actionsdk.RegistryGradleDists},
		{Host: "jcenter.bintray.com:443"},
	}

	NetworkBuild = []actionsdk.ActionAccessNetwork{
		{Host: "javadoc.io:443"},       // javadocs
		{Host: "www.javadocs.dev:443"}, // javadocs
	}

	NetworkPublish = []actionsdk.ActionAccessNetwork{
		{Host: "central.sonatype.com:443"}, // mavenCentral
		{Host: "maven.pkg.github.com:443"},
	}
)
