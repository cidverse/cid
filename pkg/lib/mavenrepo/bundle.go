// Package mavenrepo publishes maven bundles (a zip of a publication in maven repository layout, e.g. written by
// publishing to a local file repository and zipping it) to a maven repository with plain HTTP PUT uploads, the same
// requests maven / gradle send to deploy. Bundles can be signed (GPG, Sigstore) and get fresh checksums before upload.
package mavenrepo

import (
	"archive/zip"
	"bytes"
	"crypto/md5"  //nolint:gosec // maven repository checksum format, not used for security
	"crypto/sha1" //nolint:gosec // maven repository checksum format, not used for security
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"path"
	"slices"
	"strings"
	"time"
)

// MetadataFileName is the repository metadata file (artifact level: versions of an artifact).
const MetadataFileName = "maven-metadata.xml"

// ChecksumExtensions are the checksum files maven / gradle write next to every deployed file.
var ChecksumExtensions = []string{".md5", ".sha1", ".sha256", ".sha512"}

// SignatureExtensions are the signature files published next to a file (GPG, Sigstore bundle).
var SignatureExtensions = []string{".asc", ".sigstore.json", ".sigstore"}

// localMetadataNames are metadata files of a local repository (mavenLocal), never deployed.
var localMetadataNames = []string{"maven-metadata-local.xml", "_remote.repositories"}

// zipModified is the modification time of every entry written by Bundle.Zip, so equal content gives an equal zip.
var zipModified = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// Bundle is a maven publication bundle: files keyed by their maven repository path, e.g. `com/example/lib/1.0.0/lib-1.0.0.jar`.
type Bundle struct {
	files map[string][]byte
}

// Coordinate identifies a publication of a bundle (one pom).
type Coordinate struct {
	GroupID    string
	ArtifactID string
	Version    string
}

func (c Coordinate) String() string {
	return c.GroupID + ":" + c.ArtifactID + ":" + c.Version
}

// ReadBundle reads a bundle zip. Directories and local repository metadata (maven-metadata-local.xml) are skipped.
func ReadBundle(content []byte) (*Bundle, error) {
	reader, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, fmt.Errorf("failed to open maven bundle: %w", err)
	}

	b := &Bundle{files: map[string][]byte{}}
	for _, f := range reader.File {
		name := strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if f.FileInfo().IsDir() || name == "" || slices.Contains(localMetadataNames, path.Base(name)) {
			continue
		}
		if strings.Contains("/"+name+"/", "/../") {
			return nil, fmt.Errorf("invalid path in maven bundle: %s", f.Name)
		}
		rc, openErr := f.Open()
		if openErr != nil {
			return nil, fmt.Errorf("failed to read %s from maven bundle: %w", name, openErr)
		}
		data, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			return nil, fmt.Errorf("failed to read %s from maven bundle: %w", name, readErr)
		}
		b.files[name] = data
	}
	return b, nil
}

// Paths returns every file path of the bundle, sorted.
func (b *Bundle) Paths() []string {
	paths := make([]string, 0, len(b.files))
	for p := range b.files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	return paths
}

// File returns the content of the file at p.
func (b *Bundle) File(p string) ([]byte, bool) {
	content, ok := b.files[p]
	return content, ok
}

// Set adds or replaces the file at p.
func (b *Bundle) Set(p string, content []byte) {
	b.files[p] = content
}

// Delete removes the file at p.
func (b *Bundle) Delete(p string) {
	delete(b.files, p)
}

// Publications returns the coordinates of every pom in maven repository layout
// (`<group path>/<artifactId>/<version>/<artifactId>-<version>.pom`), sorted.
func (b *Bundle) Publications() []Coordinate {
	var result []Coordinate
	for _, p := range b.Paths() {
		if c, ok := pomCoordinate(p); ok {
			result = append(result, c)
		}
	}
	return result
}

// Sign adds the signature <file><extension> created by sign for every published file (no checksum, signature or
// metadata file) that has none yet, so signatures already in the bundle are kept. Returns the number of signatures added.
func (b *Bundle) Sign(extension string, sign func(content []byte) ([]byte, error)) (int, error) {
	count := 0
	for _, p := range b.Paths() {
		if !IsPublishedFile(p) {
			continue
		}
		if _, ok := b.files[p+extension]; ok {
			continue
		}
		signature, err := sign(b.files[p])
		if err != nil {
			return count, fmt.Errorf("failed to sign %s: %w", p, err)
		}
		b.files[p+extension] = signature
		count++
	}
	return count, nil
}

// UpdateChecksums replaces every checksum file of the bundle with freshly computed ones (md5, sha1, sha256, sha512)
// for every other file, signatures and metadata included, like gradle writes them.
func (b *Bundle) UpdateChecksums() {
	for _, p := range b.Paths() {
		if IsChecksum(p) {
			delete(b.files, p)
		}
	}
	for _, p := range b.Paths() {
		for ext, sum := range Checksums(b.files[p]) {
			b.files[p+ext] = []byte(sum)
		}
	}
}

// Zip writes the bundle as zip, entries sorted by path with a fixed modification time.
func (b *Bundle) Zip() ([]byte, error) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, p := range b.Paths() {
		fw, err := w.CreateHeader(&zip.FileHeader{Name: p, Method: zip.Deflate, Modified: zipModified})
		if err != nil {
			return nil, fmt.Errorf("failed to add %s to zip: %w", p, err)
		}
		if _, err = fw.Write(b.files[p]); err != nil {
			return nil, fmt.Errorf("failed to add %s to zip: %w", p, err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("failed to write zip: %w", err)
	}
	return buf.Bytes(), nil
}

// Checksums returns the hex encoded checksums of content keyed by their file extension (ChecksumExtensions).
func Checksums(content []byte) map[string]string {
	hashes := map[string]hash.Hash{
		".md5":    md5.New(),  //nolint:gosec // maven repository checksum format
		".sha1":   sha1.New(), //nolint:gosec // maven repository checksum format
		".sha256": sha256.New(),
		".sha512": sha512.New(),
	}
	result := make(map[string]string, len(hashes))
	for ext, h := range hashes {
		h.Write(content)
		result[ext] = hex.EncodeToString(h.Sum(nil))
	}
	return result
}

// IsChecksum reports whether p is a checksum file.
func IsChecksum(p string) bool {
	return hasAnySuffix(p, ChecksumExtensions)
}

// IsSignature reports whether p is a signature file.
func IsSignature(p string) bool {
	return hasAnySuffix(p, SignatureExtensions)
}

// IsMetadata reports whether p is a repository metadata file.
func IsMetadata(p string) bool {
	return path.Base(p) == MetadataFileName
}

// IsPublishedFile reports whether p is a file of a publication (jar, pom, module, ...): no checksum, signature or metadata.
func IsPublishedFile(p string) bool {
	return !IsChecksum(p) && !IsSignature(p) && !IsMetadata(p)
}

// IsSnapshot reports whether version is a snapshot version.
func IsSnapshot(version string) bool {
	return strings.HasSuffix(version, "-SNAPSHOT")
}

// owner returns the file a checksum / signature file belongs to (itself for other files), e.g.
// `lib-1.0.0.jar.asc.sha1` → `lib-1.0.0.jar`.
func owner(p string) string {
	for _, ext := range ChecksumExtensions {
		if s, ok := strings.CutSuffix(p, ext); ok {
			p = s
			break
		}
	}
	for _, ext := range SignatureExtensions {
		if s, ok := strings.CutSuffix(p, ext); ok {
			return s
		}
	}
	return p
}

// pomCoordinate parses a pom path in maven repository layout, snapshots may use unique (timestamped) file names.
func pomCoordinate(p string) (Coordinate, bool) {
	segments := strings.Split(p, "/")
	if len(segments) < 4 || !strings.HasSuffix(p, ".pom") {
		return Coordinate{}, false
	}
	artifactID, version, file := segments[len(segments)-3], segments[len(segments)-2], segments[len(segments)-1]
	prefix := artifactID + "-" + version + "."
	if base, ok := strings.CutSuffix(version, "-SNAPSHOT"); ok && !strings.HasPrefix(file, prefix) {
		prefix = artifactID + "-" + base + "-"
	}
	if !strings.HasPrefix(file, prefix) {
		return Coordinate{}, false
	}
	return Coordinate{GroupID: strings.Join(segments[:len(segments)-3], "."), ArtifactID: artifactID, Version: version}, true
}

func hasAnySuffix(s string, suffixes []string) bool {
	return slices.ContainsFunc(suffixes, func(suffix string) bool { return strings.HasSuffix(s, suffix) })
}
