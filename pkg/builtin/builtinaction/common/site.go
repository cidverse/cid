package common

import (
	"net/url"
	"strings"

	"github.com/cidverse/cid/pkg/core/actionsdk"
)

// SiteURLEnv is the env access of static site builders that need the public site url at build time
var SiteURLEnv = []actionsdk.ActionAccessEnv{
	{
		Name:        "CID_SITE_URL",
		Description: "Public base url of the site, overrides the detected pages url (NCI_PROJECT_PAGES_URL).",
	},
}

// SiteURL returns the public base url (with trailing slash) of a static site: CID_SITE_URL or NCI_PROJECT_PAGES_URL, empty if unknown
func SiteURL(env map[string]string) string {
	siteURL := env["CID_SITE_URL"]
	if siteURL == "" {
		siteURL = env["NCI_PROJECT_PAGES_URL"]
	}
	if siteURL == "" {
		return ""
	}

	return strings.TrimRight(siteURL, "/") + "/"
}

// SiteBasePath returns the path of the site url (e.g. /my-repo/), empty if unknown
func SiteBasePath(env map[string]string) string {
	siteURL := SiteURL(env)
	if siteURL == "" {
		return ""
	}

	u, err := url.Parse(siteURL)
	if err != nil {
		return ""
	}
	return strings.TrimRight(u.Path, "/") + "/"
}
