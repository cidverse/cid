package mavencommon

import (
	"fmt"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/registrymirror"
)

// MirrorArgs returns the maven args for the registry mirror (trailing space), empty without mirror
func MirrorArgs(sdk actionsdk.SDKClient, cfg *actionsdk.ConfigV1Response) (string, error) {
	if cfg == nil {
		return "", nil
	}
	m := registrymirror.Get(cfg.Mirrors, actionsdk.RegistryMaven)
	if m == nil {
		return "", nil
	}

	file := actionsdk.JoinPath(cfg.TempDir, registrymirror.MavenSettingsFile)
	if err := sdk.FileWriteV1(file, []byte(registrymirror.MavenSettings(*m))); err != nil {
		return "", fmt.Errorf("failed to write maven mirror settings: %w", err)
	}
	return fmt.Sprintf("--global-settings %q ", file), nil
}
