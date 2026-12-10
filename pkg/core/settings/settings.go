// Package settings loads the operator config file (--config), projects can't override it.
package settings

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/registrymirror"
	"go.yaml.in/yaml/v4"
)

// Settings is the operator configuration
type Settings struct {
	Mirrors map[string]actionsdk.RegistryMirror `yaml:"mirrors,omitempty" json:"mirrors,omitempty"`
}

// Load reads and validates the file (unknown keys are errors), an empty path returns empty settings
func Load(path string) (Settings, error) {
	var s Settings
	if path == "" {
		return s, nil
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return s, fmt.Errorf("failed to read config file: %w", err)
	}

	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err = decoder.Decode(&s); err != nil && !errors.Is(err, io.EOF) {
		return s, fmt.Errorf("failed to parse config file %s: %w", path, err)
	}

	if err = s.Validate(); err != nil {
		return s, fmt.Errorf("invalid config file %s: %w", path, err)
	}

	return s, nil
}

// Validate checks the settings
func (s Settings) Validate() error {
	return registrymirror.Validate(s.Mirrors)
}

// Fingerprint identifies the settings for cache keys, empty without settings
func (s Settings) Fingerprint() string {
	if len(s.Mirrors) == 0 {
		return ""
	}

	content, _ := json.Marshal(s) // maps are marshalled with sorted keys
	hash := sha256.Sum256(content)
	return hex.EncodeToString(hash[:])[:16]
}
