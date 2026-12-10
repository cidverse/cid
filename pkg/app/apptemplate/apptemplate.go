package apptemplate

import (
	"embed"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/cidverse/cid/pkg/app/appconfig"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/go-vcsapp/pkg/vcsapp"
)

//go:embed templates/*
var embedFS embed.FS

// DefaultReleaseURL is the download base of cid releases, a cid mirror proxies it
const DefaultReleaseURL = "https://github.com/cidverse/cid/releases/download"

type TemplateData struct {
	Version         string // CLI Version
	VersionFileHash string // CLI Version - SHA256 File Hash
	ReleaseURL      string // download base, shell-quoted
	MirrorUsername  string // variable holding the mirror username, empty for token auth
	MirrorPassword  string // variable holding the mirror password / token, empty without credentials
}

// Render renders a template and returns its content
func Render(templateFile string, data TemplateData) ([]byte, error) {
	content, err := embedFS.ReadFile(path.Join("templates", templateFile))
	if err != nil {
		return nil, fmt.Errorf("failed to read workflow template %s: %w", templateFile, err)
	}

	rendered, err := vcsapp.Render(string(content), data)
	if err != nil {
		return nil, fmt.Errorf("failed to render template %s: %w", templateFile, err)
	}

	return rendered, nil
}

// RenderFile renders a template file
func RenderFile(templateFile string, data TemplateData, outputFile string) error {
	template, err := Render(templateFile, data)
	if err != nil {
		return err
	}

	// create file
	err = os.MkdirAll(filepath.Dir(outputFile), os.ModePerm)
	if err != nil {
		return fmt.Errorf("failed to create workflow file parent directory: %w", err)
	}
	err = os.WriteFile(outputFile, template, 0644)
	if err != nil {
		return fmt.Errorf("failed to create workflow file: %w", err)
	}

	return nil
}

func NewTemplateData(conf appconfig.Config) TemplateData {
	return NewInstallTemplateData(conf.Version, conf.VersionHash, conf.Mirrors)
}

// NewInstallTemplateData returns the install script data, downloads use the cid mirror if configured
func NewInstallTemplateData(version string, versionHash string, mirrors map[string]actionsdk.RegistryMirror) TemplateData {
	data := TemplateData{
		Version:         version,
		VersionFileHash: versionHash,
		ReleaseURL:      shellQuote(DefaultReleaseURL),
	}
	if m, ok := mirrors[actionsdk.RegistryCID]; ok {
		data.ReleaseURL = shellQuote(strings.TrimSuffix(m.URL, "/"))
		if m.Credentials != nil { // validated variable names, safe to embed
			data.MirrorUsername = m.Credentials.Username
			data.MirrorPassword = m.Credentials.Password
		}
	}
	return data
}

// shellQuote quotes a value for bash
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
