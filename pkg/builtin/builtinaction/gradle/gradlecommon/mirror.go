package gradlecommon

import (
	"fmt"
	"strings"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/registrymirror"
)

// MirrorArgs returns the gradle args for the registry mirrors, nil without mirror
func MirrorArgs(sdk actionsdk.SDKClient, cfg *actionsdk.ConfigV1Response) ([]string, error) {
	if cfg == nil {
		return nil, nil
	}
	maven := registrymirror.Get(cfg.Mirrors, actionsdk.RegistryMaven)
	plugins := registrymirror.Get(cfg.Mirrors, actionsdk.RegistryGradlePlugins)
	if maven == nil && plugins == nil {
		return nil, nil
	}

	file := actionsdk.JoinPath(cfg.TempDir, registrymirror.GradleInitScriptFile)
	if err := sdk.FileWriteV1(file, []byte(registrymirror.GradleInitScript(maven, plugins))); err != nil {
		return nil, fmt.Errorf("failed to write gradle mirror init script: %w", err)
	}
	return []string{fmt.Sprintf(`--init-script %q`, file)}, nil
}

// MirrorWrapper returns the wrapper jar to run: a copy that downloads gradle from the distributions mirror, wrapperJar without mirror
func MirrorWrapper(sdk actionsdk.SDKClient, cfg *actionsdk.ConfigV1Response, wrapperJar string) (string, error) {
	if cfg == nil {
		return wrapperJar, nil
	}
	m := registrymirror.Get(cfg.Mirrors, actionsdk.RegistryGradleDists)
	if m == nil {
		return wrapperJar, nil
	}

	propertiesFile := strings.TrimSuffix(wrapperJar, ".jar") + ".properties"
	content, err := sdk.FileReadV1(propertiesFile)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", propertiesFile, err)
	}
	properties, ok := registrymirror.GradleWrapperProperties(content, *m)
	if !ok {
		_ = sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: "distributionUrl is no gradle.org distribution, not using the gradle-distributions mirror"})
		return wrapperJar, nil
	}

	// the wrapper reads its properties next to the jar and system properties (mirror credentials) from <jar>/../../gradle.properties
	dir := actionsdk.JoinPath(cfg.TempDir, registrymirror.GradleWrapperDir, "gradle", "wrapper")
	jar := actionsdk.JoinPath(dir, "gradle-wrapper.jar")
	if err = sdk.FileCopyV1(wrapperJar, jar); err != nil {
		return "", fmt.Errorf("failed to copy gradle wrapper: %w", err)
	}
	if err = sdk.FileWriteV1(actionsdk.JoinPath(dir, "gradle-wrapper.properties"), []byte(properties)); err != nil {
		return "", fmt.Errorf("failed to write gradle wrapper properties: %w", err)
	}
	return jar, nil
}
