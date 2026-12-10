package registrymirror

import (
	"cmp"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/cidverse/cid/pkg/core/actionsdk"
)

const (
	NpmrcFile          = "cid-mirror.npmrc"
	npmAuthVariable    = "CID_MIRROR_NPM_AUTH" // referenced by the npmrc, so the file holds no secret
	cargoTokenVariable = "CARGO_REGISTRIES_CID_MIRROR_TOKEN"

	gradleWrapperUserProperty     = "systemProp.gradle.wrapperUser"
	gradleWrapperPasswordProperty = "systemProp.gradle.wrapperPassword"
)

// Command is the mirror environment of a step's commands
type Command struct {
	Env     map[string]string
	Secrets []string // values in Env to redact
}

// CommandEnv returns the env that points the step's tools at its mirrors, credentials are read from env
func CommandEnv(mirrors map[string]actionsdk.RegistryMirror, env map[string]string, tempDir string) (Command, error) {
	result := Command{Env: make(map[string]string)}
	if len(mirrors) == 0 {
		return result, nil
	}

	for _, registry := range sortedKeys(mirrors) {
		m := mirrors[registry]
		username, password, hasCredentials := credentials(registry, m, env)
		if hasCredentials {
			result.Secrets = append(result.Secrets, password)
		}

		switch registry {
		case actionsdk.RegistryMaven, actionsdk.RegistryGradlePlugins, actionsdk.RegistryNuGet:
			if hasCredentials {
				if m.Credentials.Username != "" {
					result.Env[m.Credentials.Username] = username
				}
				result.Env[m.Credentials.Password] = password
			}
			if registry == actionsdk.RegistryMaven {
				// maven wrapper: maven distribution download
				result.Env["MVNW_REPOURL"] = strings.TrimSuffix(m.URL, "/")
				if hasCredentials {
					result.Env["MVNW_USERNAME"] = cmp.Or(username, "token")
					result.Env["MVNW_PASSWORD"] = password
				}
			}
		case actionsdk.RegistryGradleDists:
			if hasCredentials {
				if err := writeGradleWrapperCredentials(tempDir, username, password); err != nil {
					return result, err
				}
			}
		case actionsdk.RegistryGo:
			result.Env["GOPROXY"] = urlWithCredentials(m.URL, username, password, hasCredentials)
		case actionsdk.RegistryGoSumDB:
			result.Env["GOSUMDB"] = "sum.golang.org " + urlWithCredentials(m.URL, username, password, hasCredentials)
		case actionsdk.RegistryNpm:
			result.Env["NPM_CONFIG_REGISTRY"] = m.URL
			result.Env["YARN_REGISTRY"] = m.URL
			result.Env["YARN_NPM_REGISTRY_SERVER"] = m.URL
			if hasCredentials {
				npmrc, err := writeNpmrc(tempDir, m, username != "")
				if err != nil {
					return result, err
				}
				result.Env["NPM_CONFIG_USERCONFIG"] = npmrc
				if username != "" {
					auth := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
					result.Env[npmAuthVariable] = auth
					result.Env["YARN_NPM_AUTH_IDENT"] = username + ":" + password
					result.Secrets = append(result.Secrets, auth, username+":"+password)
				} else {
					result.Env[npmAuthVariable] = password
					result.Env["YARN_NPM_AUTH_TOKEN"] = password
				}
			}
		case actionsdk.RegistryPyPI:
			index := urlWithCredentials(m.URL, username, password, hasCredentials)
			result.Env["PIP_INDEX_URL"] = index
			result.Env["UV_DEFAULT_INDEX"] = index
		case actionsdk.RegistryCargo:
			if hasCredentials {
				token := password
				if username != "" {
					token = "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))
					result.Secrets = append(result.Secrets, token)
				}
				result.Env[cargoTokenVariable] = token
			}
		case actionsdk.RegistryTrivyDB:
			prefix := ociRepositoryPrefix(m.URL)
			result.Env["TRIVY_DB_REPOSITORY"] = prefix + "/trivy-db"
			result.Env["TRIVY_JAVA_DB_REPOSITORY"] = prefix + "/trivy-java-db"
			result.Env["TRIVY_CHECKS_BUNDLE_REPOSITORY"] = prefix + "/trivy-checks"
			if hasCredentials {
				result.Env["TRIVY_USERNAME"] = username
				result.Env["TRIVY_PASSWORD"] = password
			}
		}
	}

	// urls with embedded credentials
	for _, value := range result.Env {
		if strings.Contains(value, "@") {
			if u, err := url.Parse(strings.TrimPrefix(value, "sum.golang.org ")); err == nil && u.User != nil {
				result.Secrets = append(result.Secrets, value, u.User.String())
			}
		}
	}

	return result, nil
}

// credentials returns the credential values, false if none are configured or set
func credentials(registry string, m actionsdk.RegistryMirror, env map[string]string) (string, string, bool) {
	if m.Credentials == nil {
		return "", "", false
	}

	password := env[m.Credentials.Password]
	if password == "" {
		slog.With("registry", registry).With("variable", m.Credentials.Password).Warn("registry mirror credential variable is not set, using the mirror without authentication")
		return "", "", false
	}

	username := ""
	if m.Credentials.Username != "" {
		username = env[m.Credentials.Username]
		if username == "" {
			slog.With("registry", registry).With("variable", m.Credentials.Username).Warn("registry mirror credential variable is not set, using the mirror without authentication")
			return "", "", false
		}
	}

	return username, password, true
}

// urlWithCredentials adds basic auth to the url, username defaults to "token"
func urlWithCredentials(rawURL string, username string, password string, hasCredentials bool) string {
	if !hasCredentials {
		return rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	if username == "" {
		username = "token"
	}
	u.User = url.UserPassword(username, password)
	return u.String()
}

// ociRepositoryPrefix returns host[:port]/path of the url
func ociRepositoryPrefix(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return strings.TrimSuffix(u.Host+u.Path, "/")
}

// writeGradleWrapperCredentials writes the credentials as system properties to the wrapper root's gradle.properties
func writeGradleWrapperCredentials(tempDir string, username string, password string) error {
	if username == "" {
		username = "token"
	}
	dir := filepath.Join(tempDir, GradleWrapperDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create gradle wrapper dir: %w", err)
	}

	content := "# generated by cid: credentials of the gradle distributions mirror\n" +
		gradleWrapperUserProperty + "=" + propertiesEscape(username) + "\n" +
		gradleWrapperPasswordProperty + "=" + propertiesEscape(password) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "gradle.properties"), []byte(content), 0o600); err != nil {
		return fmt.Errorf("failed to write gradle wrapper credentials: %w", err)
	}
	return nil
}

// GradleWrapperCredentials returns the credentials written by CommandEnv, empty if there are none
func GradleWrapperCredentials(tempDir string) (string, string) {
	content, err := os.ReadFile(filepath.Join(tempDir, GradleWrapperDir, "gradle.properties"))
	if err != nil {
		return "", ""
	}

	var username, password string
	for _, line := range strings.Split(string(content), "\n") {
		key, value, _ := strings.Cut(line, "=")
		switch key {
		case gradleWrapperUserProperty:
			username = propertiesUnescape(value)
		case gradleWrapperPasswordProperty:
			password = propertiesUnescape(value)
		}
	}
	return username, password
}

// propertiesEscape escapes a java properties value (ascii only, properties files are read as ISO-8859-1)
func propertiesEscape(value string) string {
	var b strings.Builder
	for i, r := range value {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == ' ' && i == 0:
			b.WriteString(`\ `)
		case r < 0x20 || r > 0x7e:
			for _, u := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(&b, `\u%04x`, u)
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// propertiesUnescape reverses propertiesEscape
func propertiesUnescape(value string) string {
	var units []uint16
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c == '\\' && i+1 < len(value) {
			i++
			c = value[i]
			switch c {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			case 'u':
				if i+4 < len(value) {
					if u, err := strconv.ParseUint(value[i+1:i+5], 16, 16); err == nil {
						units = append(units, uint16(u))
						i += 4
						continue
					}
				}
			}
		}
		units = append(units, uint16(c))
	}
	return string(utf16.Decode(units))
}

// writeNpmrc writes the npm user config, the auth is read from npmAuthVariable
func writeNpmrc(tempDir string, m actionsdk.RegistryMirror, basicAuth bool) (string, error) {
	u, err := url.Parse(m.URL)
	if err != nil {
		return "", fmt.Errorf("invalid npm mirror url: %w", err)
	}
	path := u.Path
	if !strings.HasSuffix(path, "/") {
		path += "/"
	}

	key := "_authToken"
	if basicAuth {
		key = "_auth"
	}
	content := fmt.Sprintf("registry=%s\n//%s%s:%s=${%s}\n", m.URL, u.Host, path, key, npmAuthVariable)

	file := filepath.Join(tempDir, NpmrcFile)
	if err = os.WriteFile(file, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("failed to write npm mirror config: %w", err)
	}
	return file, nil
}
