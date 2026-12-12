package mavenrepo

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// snapshotTimestampLayout is the timestamp of unique snapshot versions, e.g. `1.0.0-20260101.120000-3`.
const snapshotTimestampLayout = "20060102.150405"

var uniqueSnapshotSuffix = regexp.MustCompile(`^\d{8}\.\d{6}-\d+`)

type Snapshot struct {
	Timestamp   string `xml:"timestamp,omitempty"`
	BuildNumber int    `xml:"buildNumber,omitempty"`
}

type SnapshotVersions struct {
	SnapshotVersion []SnapshotVersion `xml:"snapshotVersion"`
}

type SnapshotVersion struct {
	Classifier string `xml:"classifier,omitempty"`
	Extension  string `xml:"extension"`
	Value      string `xml:"value"`
	Updated    string `xml:"updated"`
}

// ResolveSnapshots renames snapshot files to the next unique version in the repository and writes their metadata.
// Drops checksums and signatures, call UpdateChecksums after.
func (r Repository) ResolveSnapshots(ctx context.Context, b *Bundle, now time.Time) error {
	now = now.UTC()
	timestamp := now.Format(snapshotTimestampLayout)
	updated := now.Format(metadataTimestampLayout)

	for _, c := range b.Publications() {
		if !IsSnapshot(c.Version) {
			continue
		}
		artifactDir := strings.ReplaceAll(c.GroupID, ".", "/") + "/" + c.ArtifactID
		versionDir := artifactDir + "/" + c.Version
		versionMetadata := versionDir + "/" + MetadataFileName

		buildNumber, err := r.snapshotBuildNumber(ctx, versionMetadata)
		if err != nil {
			return err
		}
		buildNumber++
		uniqueVersion := fmt.Sprintf("%s-%s-%d", strings.TrimSuffix(c.Version, "-SNAPSHOT"), timestamp, buildNumber)

		metadata := Metadata{
			ModelVersion: "1.1.0",
			GroupID:      c.GroupID,
			ArtifactID:   c.ArtifactID,
			Version:      c.Version,
			Versioning: &Versioning{
				Snapshot:         &Snapshot{Timestamp: timestamp, BuildNumber: buildNumber},
				LastUpdated:      updated,
				SnapshotVersions: &SnapshotVersions{},
			},
		}
		renamed := map[string]string{}
		for _, p := range b.Paths() {
			if path.Dir(p) != versionDir {
				continue
			}
			if IsMetadata(owner(p)) {
				b.Delete(p)
				continue
			}
			rest, ok := snapshotFileSuffix(path.Base(p), c.ArtifactID, c.Version)
			if !ok {
				return fmt.Errorf("unexpected file name %s in snapshot %s", p, c)
			}
			content, _ := b.File(p)
			b.Delete(p)
			if IsChecksum(p) || IsSignature(p) {
				continue // checksums are replaced by UpdateChecksums
			}
			newName := c.ArtifactID + "-" + uniqueVersion + rest
			renamed[path.Base(p)] = newName
			b.Set(versionDir+"/"+newName, content)

			classifier, extension := splitClassifier(rest)
			metadata.Versioning.SnapshotVersions.SnapshotVersion = append(metadata.Versioning.SnapshotVersions.SnapshotVersion, SnapshotVersion{
				Classifier: classifier,
				Extension:  extension,
				Value:      uniqueVersion,
				Updated:    updated,
			})
		}
		rewriteModuleFiles(b, versionDir, renamed, "", "")

		content, err := encodeMetadata(metadata)
		if err != nil {
			return err
		}
		b.Set(versionMetadata, content)

		artifactMetadata := artifactDir + "/" + MetadataFileName
		if _, ok := b.File(artifactMetadata); !ok {
			content, err = encodeMetadata(Metadata{
				GroupID:    c.GroupID,
				ArtifactID: c.ArtifactID,
				Versioning: &Versioning{Latest: c.Version, Versions: &Versions{Version: []string{c.Version}}, LastUpdated: updated},
			})
			if err != nil {
				return err
			}
			b.Set(artifactMetadata, content)
		}
	}
	return nil
}

// Retarget returns a copy of the bundle moved from version from to version to (e.g. main-abc1234-SNAPSHOT → main-SNAPSHOT).
// from is replaced as plain text in poms and module files, so it must be unique (e.g. contain the commit hash).
func (b *Bundle) Retarget(from string, to string) (*Bundle, error) {
	out := &Bundle{files: map[string][]byte{}}
	renamed := map[string]string{}
	var versionDirs []string
	for _, p := range b.Paths() {
		content := b.files[p]
		if IsMetadata(owner(p)) {
			// version level metadata is written by ResolveSnapshots
			if IsMetadata(p) && path.Base(path.Dir(p)) != from {
				out.files[p] = bytes.ReplaceAll(content, []byte(">"+from+"<"), []byte(">"+to+"<"))
			}
			continue
		}
		segments := strings.Split(p, "/")
		if len(segments) < 4 || segments[len(segments)-2] != from {
			return nil, fmt.Errorf("file %s is not part of version %s", p, from)
		}
		artifactID, name := segments[len(segments)-3], segments[len(segments)-1]
		newName, ok := retargetFileName(name, artifactID, from, to)
		if !ok {
			return nil, fmt.Errorf("unexpected file name %s in version %s", p, from)
		}
		renamed[name] = newName
		versionDir := strings.Join(segments[:len(segments)-2], "/") + "/" + to
		if !slices.Contains(versionDirs, versionDir) {
			versionDirs = append(versionDirs, versionDir)
		}
		out.files[versionDir+"/"+newName] = content
	}
	for _, dir := range versionDirs {
		rewriteModuleFiles(out, dir, renamed, from, to)
		for _, p := range out.Paths() {
			if path.Dir(p) == dir && strings.HasSuffix(p, ".pom") {
				out.setRewritten(p, bytes.ReplaceAll(out.files[p], []byte(from), []byte(to)))
			}
		}
	}
	return out, nil
}

// retargetFileName handles plain (`lib-1.0-SNAPSHOT.jar`) and unique (`lib-1.0-20260101.120000-1.jar`) names.
func retargetFileName(name string, artifactID string, from string, to string) (string, bool) {
	if rest, ok := strings.CutPrefix(name, artifactID+"-"+from); ok {
		return artifactID + "-" + to + rest, true
	}
	if !IsSnapshot(from) || !IsSnapshot(to) {
		return "", false
	}
	rest, ok := strings.CutPrefix(name, artifactID+"-"+strings.TrimSuffix(from, "-SNAPSHOT")+"-")
	if !ok || !uniqueSnapshotSuffix.MatchString(rest) {
		return "", false
	}
	return artifactID + "-" + strings.TrimSuffix(to, "-SNAPSHOT") + "-" + rest, true
}

// rewriteModuleFiles updates file references and the version (if from is set) in the Gradle module files of dir.
func rewriteModuleFiles(b *Bundle, dir string, renamed map[string]string, from string, to string) {
	for _, p := range b.Paths() {
		if path.Dir(p) != dir || !strings.HasSuffix(p, ".module") {
			continue
		}
		content := b.files[p]
		for oldName, newName := range renamed {
			content = bytes.ReplaceAll(content, []byte(`"`+oldName+`"`), []byte(`"`+newName+`"`))
		}
		if from != "" {
			content = bytes.ReplaceAll(content, []byte(from), []byte(to))
		}
		b.setRewritten(p, content)
	}
}

// setRewritten drops the signatures of p when its content changed.
func (b *Bundle) setRewritten(p string, content []byte) {
	if bytes.Equal(b.files[p], content) {
		return
	}
	b.files[p] = content
	for _, ext := range SignatureExtensions {
		delete(b.files, p+ext)
	}
}

// snapshotBuildNumber returns the repository's current build number, 0 if there is none.
func (r Repository) snapshotBuildNumber(ctx context.Context, p string) (int, error) {
	remote, status, err := r.get(ctx, p)
	if err != nil {
		return 0, err
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return 0, nil
	default:
		return 0, fmt.Errorf("failed to fetch %s: status %d", p, status)
	}
	var m Metadata
	if err = xml.Unmarshal(remote, &m); err != nil {
		return 0, fmt.Errorf("failed to parse %s: %w", p, err)
	}
	if m.Versioning == nil || m.Versioning.Snapshot == nil {
		return 0, nil
	}
	return m.Versioning.Snapshot.BuildNumber, nil
}

// snapshotFileSuffix returns the part after the (plain or unique) version of a file name, e.g. `-sources.jar`.
func snapshotFileSuffix(name string, artifactID string, version string) (string, bool) {
	if rest, ok := strings.CutPrefix(name, artifactID+"-"+version); ok {
		return rest, true
	}
	rest, ok := strings.CutPrefix(name, artifactID+"-"+strings.TrimSuffix(version, "-SNAPSHOT")+"-")
	if !ok {
		return "", false
	}
	loc := uniqueSnapshotSuffix.FindStringIndex(rest)
	if loc == nil {
		return "", false
	}
	return rest[loc[1]:], true
}

// splitClassifier splits a file name suffix into classifier and extension: `-sources.jar.asc` → `sources`, `jar.asc`.
func splitClassifier(rest string) (string, string) {
	if classifierAndExt, ok := strings.CutPrefix(rest, "-"); ok {
		classifier, extension, _ := strings.Cut(classifierAndExt, ".")
		return classifier, extension
	}
	return "", strings.TrimPrefix(rest, ".")
}

func encodeMetadata(m Metadata) ([]byte, error) {
	out, err := xml.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to encode metadata: %w", err)
	}
	return append([]byte(xml.Header), append(out, '\n')...), nil
}

func isSnapshotMetadata(m Metadata) bool {
	return m.Versioning != nil && m.Versioning.Snapshot != nil
}
