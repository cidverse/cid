package changelogcommon

import (
	"net/url"
	"regexp"
	"strings"
)

// NewReleaseVerification returns the verification of a release attestation signed by a job of the project, nil for
// hosts without public Sigstore signing (only github.com / gitlab.com).
func NewReleaseVerification(projectURL string, bundle string) *ReleaseVerification {
	u, err := url.Parse(strings.TrimSuffix(projectURL, "/"))
	if err != nil {
		return nil
	}
	path := strings.TrimPrefix(u.Path, "/")
	if path == "" {
		return nil
	}
	identityPrefix := "https://" + u.Host + "/" + path + "/"

	switch u.Host {
	case "github.com":
		// certificate identity: https://github.com/<owner>/<repo>/.github/workflows/<file>@<ref>
		return &ReleaseVerification{
			Bundle:                    bundle,
			Repository:                path,
			GitHub:                    true,
			CertificateIdentityRegexp: "^" + regexp.QuoteMeta(identityPrefix),
			CertificateOIDCIssuer:     "https://token.actions.githubusercontent.com",
		}
	case "gitlab.com":
		// certificate identity: https://gitlab.com/<group>/<project>//<ci config path>@<ref>
		return &ReleaseVerification{
			Bundle:                    bundle,
			Repository:                path,
			CertificateIdentityRegexp: "^" + regexp.QuoteMeta(identityPrefix+"/"),
			CertificateOIDCIssuer:     "https://gitlab.com",
		}
	}
	return nil
}
