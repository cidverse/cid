package gradlecommon

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/hash"
	"github.com/cidverse/cid/pkg/lib/registrymirror"

	"github.com/cidverse/cidverseutils/filesystem"
)

// VerifyGradleWrapper checks the wrapper jar and distribution checksum against the official gradle checksums
func VerifyGradleWrapper(moduleDir string, cfg *actionsdk.ConfigV1Response) error {
	wrapperJar := actionsdk.JoinPath(moduleDir, "gradle", "wrapper", "gradle-wrapper.jar")
	wrapperProperties := actionsdk.JoinPath(moduleDir, "gradle", "wrapper", "gradle-wrapper.properties")

	// check for presence of the gradle wrapper files that are verified
	var missing []string
	for _, file := range []string{wrapperProperties, wrapperJar} {
		if !filesystem.FileExists(file) {
			missing = append(missing, file)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("required gradle wrapper files are missing: %s", strings.Join(missing, ", "))
	}

	// read gradle-wrapper.properties
	props, err := ParseGradleWrapperProperties(wrapperProperties)
	if err != nil {
		return fmt.Errorf("failed to parse gradle-wrapper.properties file: %w", err)
	}

	// find release
	version := ParseVersionInDistributionURL(props["distributionUrl"])
	if version == "" {
		return fmt.Errorf("failed to parse gradle version from distributionUrl: %s", props["distributionUrl"])
	}
	release, err := FindGradleRelease(version, distributionMirror(cfg))
	if err != nil {
		return fmt.Errorf("failed to find gradle release for version %s: %w", version, err)
	}

	// distribution checksum
	if release.Checksum != props["distributionSha256Sum"] {
		return fmt.Errorf("distributionSha256Sum does not match expected value: %s != %s", release.Checksum, props["distributionSha256Sum"])
	}

	// verify checksums
	wrapperHash, err := hash.HashFileSHA256(wrapperJar)
	if err != nil {
		return fmt.Errorf("failed to hash gradle/wrapper/gradle-wrapper.jar: %w", err)
	}
	if wrapperHash != release.WrapperChecksum {
		return fmt.Errorf("gradle/wrapper/gradle-wrapper.jar checksum does not match expected value: %s != %s", wrapperHash, release.WrapperChecksum)
	}

	return nil
}

// distributionMirror returns the gradle-distributions mirror with the credentials written by the executor, nil without mirror
func distributionMirror(cfg *actionsdk.ConfigV1Response) *DistributionMirror {
	if cfg == nil {
		return nil
	}
	m := registrymirror.Get(cfg.Mirrors, actionsdk.RegistryGradleDists)
	if m == nil {
		return nil
	}
	username, password := registrymirror.GradleWrapperCredentials(cfg.TempDir)
	return &DistributionMirror{Mirror: *m, Username: username, Password: password}
}

func ParseGradleWrapperProperties(filePath string) (map[string]string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	props := make(map[string]string)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) > 0 && line[0] != '#' {
			fields := strings.SplitN(line, "=", 2)
			if len(fields) == 2 {
				// unescape values
				fields[1] = strings.ReplaceAll(fields[1], "\\:", ":")

				// trim spaces from the key and value
				props[strings.TrimSpace(fields[0])] = strings.TrimSpace(fields[1])
			}
		}
	}

	if err = scanner.Err(); err != nil {
		return nil, err
	}

	return props, nil
}

func ParseVersionInDistributionURL(url string) string {
	re := regexp.MustCompile(`^https://services\.gradle\.org/distributions/gradle-(\d+(\.\d+)*)-(bin|all)\.[a-z]{3}$`)
	matches := re.FindStringSubmatch(url)
	if len(matches) < 2 {
		return ""
	}
	return matches[1]
}
