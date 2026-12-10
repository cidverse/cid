// Package registrymirror replaces upstream package registries with operator-configured mirrors.
package registrymirror

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/cidverse/cid/pkg/core/actionsdk"
)

// ID is the repository / source id of the mirror in generated tool configurations
const ID = "cid-mirror"

var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Validate checks registry types, urls and credential variable names
func Validate(mirrors map[string]actionsdk.RegistryMirror) error {
	var errs []error
	for _, registry := range sortedKeys(mirrors) {
		m := mirrors[registry]
		if !slices.Contains(actionsdk.Registries, registry) {
			errs = append(errs, fmt.Errorf("mirror %q: unknown registry type, supported: %s", registry, strings.Join(actionsdk.Registries, ", ")))
			continue
		}

		u, err := url.Parse(m.URL)
		switch {
		case err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "":
			errs = append(errs, fmt.Errorf("mirror %q: url %q must be an absolute http(s) url", registry, m.URL))
		case u.User != nil:
			errs = append(errs, fmt.Errorf("mirror %q: url must not contain credentials, use credentials.username / credentials.password (variable names)", registry))
		case u.RawQuery != "" || u.Fragment != "":
			errs = append(errs, fmt.Errorf("mirror %q: url must not contain a query or fragment", registry))
		}

		if c := m.Credentials; c != nil && registry == actionsdk.RegistryCIDOCI {
			errs = append(errs, fmt.Errorf("mirror %q: credentials are not supported, the images are pulled anonymously", registry))
		} else if c != nil {
			if c.Password == "" {
				errs = append(errs, fmt.Errorf("mirror %q: credentials.password (variable name) is required", registry))
			}
			for _, name := range []string{c.Username, c.Password} {
				if name != "" && !variableName.MatchString(name) {
					errs = append(errs, fmt.Errorf("mirror %q: credentials must name variables, %q is not a valid variable name", registry, name))
				}
			}
		}
	}

	return errors.Join(errs...)
}

// Endpoint returns the host:port of the mirror, the port defaults to the scheme's port
func Endpoint(m actionsdk.RegistryMirror) string {
	u, err := url.Parse(m.URL)
	if err != nil || u.Hostname() == "" {
		return ""
	}

	port := u.Port()
	if port == "" {
		port = map[string]string{"https": "443", "http": "80"}[u.Scheme]
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// ApplyNetwork replaces the entries of mirrored registries with the mirror and returns the used mirrors
func ApplyNetwork(network []actionsdk.ActionAccessNetwork, mirrors map[string]actionsdk.RegistryMirror) ([]actionsdk.ActionAccessNetwork, map[string]actionsdk.RegistryMirror) {
	if len(mirrors) == 0 {
		return network, nil
	}

	var result []actionsdk.ActionAccessNetwork
	var order []string
	replaced := make(map[string][]actionsdk.ActionAccessNetwork)
	for _, n := range network {
		if _, mirrored := mirrors[n.Registry]; n.Registry != "" && mirrored {
			if _, seen := replaced[n.Registry]; !seen {
				order = append(order, n.Registry)
			}
			replaced[n.Registry] = append(replaced[n.Registry], n)
			continue
		}
		result = append(result, n)
	}
	if len(order) == 0 {
		return network, nil
	}

	used := make(map[string]actionsdk.RegistryMirror, len(order))
	for _, registry := range order {
		m := mirrors[registry]
		used[registry] = m
		result = append(result, actionsdk.ActionAccessNetwork{Host: Endpoint(m), HTTPRules: mirrorHTTPRules(replaced[registry])})
	}
	return result, used
}

// ReplacedHosts returns the hosts ApplyNetwork replaces
func ReplacedHosts(network []actionsdk.ActionAccessNetwork, mirrors map[string]actionsdk.RegistryMirror) []string {
	var result []string
	for _, n := range network {
		if _, mirrored := mirrors[n.Registry]; n.Registry != "" && mirrored && !slices.Contains(result, n.Host) {
			result = append(result, n.Host)
		}
	}
	return result
}

// mirrorHTTPRules keeps the allowed methods of the replaced entries on any path, nil if one allows everything
func mirrorHTTPRules(replaced []actionsdk.ActionAccessNetwork) []actionsdk.ActionAccessNetworkHTTPRule {
	var rules []actionsdk.ActionAccessNetworkHTTPRule
	seen := make(map[string]struct{})
	for _, n := range replaced {
		if len(n.HTTPRules) == 0 {
			return nil
		}
		for _, r := range n.HTTPRules {
			if len(r.Methods) == 0 {
				return nil
			}
			methods := slices.Clone(r.Methods)
			slices.Sort(methods)
			key := strings.Join(methods, ",")
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			rules = append(rules, actionsdk.ActionAccessNetworkHTTPRule{Methods: methods})
		}
	}
	return rules
}

// CredentialVariables returns the variable names of the credentials of all mirrors, sorted
func CredentialVariables(mirrors map[string]actionsdk.RegistryMirror) []string {
	var result []string
	for _, m := range mirrors {
		if m.Credentials == nil {
			continue
		}
		for _, name := range []string{m.Credentials.Username, m.Credentials.Password} {
			if name != "" && !slices.Contains(result, name) {
				result = append(result, name)
			}
		}
	}
	slices.Sort(result)
	return result
}

// Get returns the mirror of a registry, nil if none is configured
func Get(mirrors map[string]actionsdk.RegistryMirror, registry string) *actionsdk.RegistryMirror {
	if m, ok := mirrors[registry]; ok {
		return &m
	}
	return nil
}

func sortedKeys(m map[string]actionsdk.RegistryMirror) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
