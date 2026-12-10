package common

import (
	"fmt"

	"github.com/cidverse/cid/pkg/core/actionsdk"
)

// MirrorConfigFile writes the tool config of a registry mirror and returns its path, empty without mirror
func MirrorConfigFile(sdk actionsdk.SDKClient, cfg *actionsdk.ConfigV1Response, registry string, file string, content func(actionsdk.RegistryMirror) string) (string, error) {
	if cfg == nil {
		return "", nil
	}
	m, ok := cfg.Mirrors[registry]
	if !ok {
		return "", nil
	}

	path := actionsdk.JoinPath(cfg.TempDir, file)
	if err := sdk.FileWriteV1(path, []byte(content(m))); err != nil {
		return "", fmt.Errorf("failed to write %s mirror configuration: %w", registry, err)
	}
	return path, nil
}
