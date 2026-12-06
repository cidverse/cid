package common

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/cidverse/cid/pkg/core/actionsdk"
)

const (
	// BinaryFormatJar is the artifact format of executable jars, stored as Type `binary`.
	BinaryFormatJar = "jar"
	// ArtifactTypeMavenBundle is the artifact type of maven bundles (a zip of the publication in maven repository
	// layout, e.g. `com/example/lib/1.0.0/lib-1.0.0.jar`), as uploaded to the Maven Central Portal or other repositories.
	ArtifactTypeMavenBundle = "maven-bundle"
	// ArtifactFormatZip is the artifact format of maven bundles.
	ArtifactFormatZip = "zip"
)

// JavaArtifactOutputArtifacts are the artifact types declared by java build actions for discovered jars / bundles.
var JavaArtifactOutputArtifacts = []actionsdk.ActionArtifactType{
	{Type: "binary"},
	{Type: ArtifactTypeMavenBundle, Format: ArtifactFormatZip},
}

// JavaArtifactDiscovery describes where a java build system writes jars and Maven Central Portal bundles.
type JavaArtifactDiscovery struct {
	// JarDirs are the jar output directories relative to each project directory, e.g. "build/libs".
	JarDirs []string
	// BundleDirs are the bundle output directories relative to each project directory, e.g. "build/distributions".
	BundleDirs []string
	// BundleSuffixes are the file name suffixes of bundles in BundleDirs, e.g. ".bundle.zip".
	BundleSuffixes []string
	// BundleRootOnly only checks BundleDirs of the module directory, not of its submodules: the root bundle of a
	// multi-project build contains every publication, bundles of the subprojects would only duplicate it.
	BundleRootOnly bool
}

// nonExecutableJarSuffixes are jar classifiers that never are the application, even with a Main-Class.
var nonExecutableJarSuffixes = []string{"-sources.jar", "-javadoc.jar", "-plain.jar", "-tests.jar", "-test.jar", "-test-fixtures.jar"}

// mavenBundleSkippedSuffixes are signature / checksum files in a bundle, they describe the other entries.
var mavenBundleSkippedSuffixes = []string{".asc", ".md5", ".sha1", ".sha256", ".sha512", ".sigstore.json", ".sigstore"}

// mavenBundleSkippedNames are repository metadata files in a bundle: no published artifact, the repository (e.g. Maven
// Central) generates its own, and `<lastUpdated>` is a build timestamp, so their digest never matches a published file.
var mavenBundleSkippedNames = []string{"maven-metadata.xml", "maven-metadata-local.xml"}

// IsExecutableJar reports whether content is a jar whose manifest declares a Main-Class.
func IsExecutableJar(content []byte) bool {
	reader, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return false
	}
	for _, f := range reader.File {
		if f.Name != "META-INF/MANIFEST.MF" {
			continue
		}
		rc, openErr := f.Open()
		if openErr != nil {
			return false
		}
		defer rc.Close()
		return manifestAttribute(rc, "Main-Class") != ""
	}
	return false
}

// manifestAttribute returns the value of a main section attribute of a jar manifest (continuation lines start with a space).
func manifestAttribute(r io.Reader, name string) string {
	scanner := bufio.NewScanner(r)
	var key, value string
	flush := func() string {
		if strings.EqualFold(key, name) {
			return strings.TrimSpace(value)
		}
		return ""
	}
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" { // end of the main section
			break
		}
		if strings.HasPrefix(line, " ") {
			value += line[1:]
			continue
		}
		if v := flush(); v != "" {
			return v
		}
		key, value, _ = strings.Cut(line, ":")
	}
	return flush()
}

// isReleaseJarName reports whether a jar file name can be an executable release jar, excluding classifiers that never
// are the application and the unshaded jar maven-shade-plugin keeps as original-<name>.
func isReleaseJarName(name string) bool {
	if strings.HasPrefix(name, "original-") {
		return false
	}
	return !slices.ContainsFunc(nonExecutableJarSuffixes, func(s string) bool { return strings.HasSuffix(name, s) })
}

// MavenBundleEntry is a file of a Maven Central Portal bundle.
type MavenBundleEntry struct {
	// Path is the maven repository path, e.g. `com/example/lib/1.0.0/lib-1.0.0.jar`.
	Path   string
	SHA256 string
}

// MavenBundleEntries returns the published files of a Maven Central Portal bundle with their digests, sorted by path.
// Signatures and checksums (.asc, .md5, .sha1, .sha256, .sha512, .sigstore.json) and repository metadata
// (maven-metadata.xml) are skipped.
func MavenBundleEntries(content []byte) ([]MavenBundleEntry, error) {
	reader, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, fmt.Errorf("failed to open maven bundle: %w", err)
	}

	var entries []MavenBundleEntry
	for _, f := range reader.File {
		if f.FileInfo().IsDir() || slices.ContainsFunc(mavenBundleSkippedSuffixes, func(s string) bool { return strings.HasSuffix(f.Name, s) }) ||
			slices.Contains(mavenBundleSkippedNames, path.Base(f.Name)) {
			continue
		}
		rc, openErr := f.Open()
		if openErr != nil {
			return nil, fmt.Errorf("failed to read %s from maven bundle: %w", f.Name, openErr)
		}
		h := sha256.New()
		_, copyErr := io.Copy(h, rc)
		_ = rc.Close()
		if copyErr != nil {
			return nil, fmt.Errorf("failed to read %s from maven bundle: %w", f.Name, copyErr)
		}
		entries = append(entries, MavenBundleEntry{Path: strings.TrimPrefix(f.Name, "/"), SHA256: hex.EncodeToString(h.Sum(nil))})
	}

	slices.SortFunc(entries, func(a, b MavenBundleEntry) int { return strings.Compare(a.Path, b.Path) })
	return entries, nil
}

// IsMavenBundle reports whether content is a Maven Central Portal bundle: a zip with at least one pom in maven
// repository layout (`<group path>/<artifactId>/<version>/<artifactId>-<version>.pom`). Snapshots published to a
// repository use unique (timestamped) file names, `<artifactId>-<base version>-<yyyyMMdd.HHmmss>-<build>.pom` in the
// `<base version>-SNAPSHOT` directory, so for those only `<artifactId>-<base version>-` is matched.
func IsMavenBundle(content []byte) bool {
	reader, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return false
	}
	for _, f := range reader.File {
		segments := strings.Split(strings.TrimPrefix(f.Name, "/"), "/")
		if len(segments) < 4 || !strings.HasSuffix(f.Name, ".pom") {
			continue
		}
		artifactID, version, file := segments[len(segments)-3], segments[len(segments)-2], segments[len(segments)-1]
		prefix := artifactID + "-" + version
		if base, ok := strings.CutSuffix(version, "-SNAPSHOT"); ok {
			prefix = artifactID + "-" + base + "-"
		}
		if strings.HasPrefix(file, prefix) {
			return true
		}
	}
	return false
}

// DiscoverJavaArtifacts checks the jar and bundle output directories of the module and every submodule directory
// (bundles only in the module directory with BundleRootOnly).
// Executable jars (manifest Main-Class) are stored as `binary` / `jar`, Maven Central Portal bundles (verified by
// content) as ArtifactTypeMavenBundle. Files are stored under their file name, a name seen twice in the module is
// stored once (the first, in SBOMProjectDirs order).
func DiscoverJavaArtifacts(sdk actionsdk.SDKClient, module *actionsdk.ProjectModule, discovery JavaArtifactDiscovery) error {
	stored := map[string]bool{}
	store := func(file string, artifactType string, format string) error {
		name := path.Base(file)
		if stored[artifactType+"|"+name] {
			_ = sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: "artifact with the same name already stored for this module, skipping", Context: map[string]interface{}{"file": file, "type": artifactType}})
			return nil
		}
		if _, _, err := sdk.ArtifactUploadV1(actionsdk.ArtifactUploadRequest{File: file, Module: module.Slug, Type: artifactType, Format: format}); err != nil {
			return fmt.Errorf("failed to store %s: %w", file, err)
		}
		stored[artifactType+"|"+name] = true
		_ = sdk.LogV1(actionsdk.LogV1Request{Level: "info", Message: "discovered " + artifactType, Context: map[string]interface{}{"file": file, "format": format}})
		return nil
	}

	for _, dir := range SBOMProjectDirs(module) {
		for _, jarDir := range discovery.JarDirs {
			files, err := listDir(sdk, actionsdk.JoinPath(module.ModuleDir, path.Join(dir, jarDir)), []string{".jar"})
			if err != nil {
				return err
			}
			for _, file := range files {
				if !isReleaseJarName(path.Base(file)) {
					continue
				}
				content, readErr := sdk.FileReadV1(file)
				if readErr != nil {
					return fmt.Errorf("failed to read %s: %w", file, readErr)
				}
				if !IsExecutableJar([]byte(content)) {
					continue
				}
				if err = store(file, "binary", BinaryFormatJar); err != nil {
					return err
				}
			}
		}

		if discovery.BundleRootOnly && dir != "." {
			continue
		}
		for _, bundleDir := range discovery.BundleDirs {
			files, err := listDir(sdk, actionsdk.JoinPath(module.ModuleDir, path.Join(dir, bundleDir)), discovery.BundleSuffixes)
			if err != nil {
				return err
			}
			for _, file := range files {
				content, readErr := sdk.FileReadV1(file)
				if readErr != nil {
					return fmt.Errorf("failed to read %s: %w", file, readErr)
				}
				if !IsMavenBundle([]byte(content)) {
					_ = sdk.LogV1(actionsdk.LogV1Request{Level: "warn", Message: "file at bundle location is not a maven central bundle, skipping", Context: map[string]interface{}{"file": file}})
					continue
				}
				if err = store(file, ArtifactTypeMavenBundle, ArtifactFormatZip); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

// listDir returns the files directly in dir (not in subdirectories) with one of the suffixes, sorted by path.
func listDir(sdk actionsdk.SDKClient, dir string, suffixes []string) ([]string, error) {
	if !sdk.FileExistsV1(dir) {
		return nil, nil
	}
	files, err := sdk.FileListV1(actionsdk.FileV1Request{Directory: dir, Extensions: suffixes})
	if err != nil {
		return nil, fmt.Errorf("failed to list %s: %w", dir, err)
	}

	var result []string
	for _, f := range files {
		p := strings.ReplaceAll(f.Path, "\\", "/")
		if path.Dir(p) == strings.TrimSuffix(strings.ReplaceAll(dir, "\\", "/"), "/") {
			result = append(result, f.Path)
		}
	}
	slices.Sort(result)
	return result, nil
}
