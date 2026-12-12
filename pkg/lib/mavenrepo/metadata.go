package mavenrepo

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"slices"
	"time"
)

// metadataTimestampLayout is the format of `<lastUpdated>` (UTC).
const metadataTimestampLayout = "20060102150405"

// Metadata is a maven-metadata.xml file: artifact level (versions of an artifact) or group level (maven plugin prefixes).
// Version level (snapshot) metadata is written by ResolveSnapshots.
type Metadata struct {
	XMLName      xml.Name    `xml:"metadata"`
	ModelVersion string      `xml:"modelVersion,attr,omitempty"`
	GroupID      string      `xml:"groupId,omitempty"`
	ArtifactID   string      `xml:"artifactId,omitempty"`
	Version      string      `xml:"version,omitempty"`
	Versioning   *Versioning `xml:"versioning,omitempty"`
	Plugins      *Plugins    `xml:"plugins,omitempty"`
}

type Versioning struct {
	Latest           string            `xml:"latest,omitempty"`
	Release          string            `xml:"release,omitempty"`
	Versions         *Versions         `xml:"versions,omitempty"`
	Snapshot         *Snapshot         `xml:"snapshot,omitempty"`
	LastUpdated      string            `xml:"lastUpdated,omitempty"`
	SnapshotVersions *SnapshotVersions `xml:"snapshotVersions,omitempty"`
}

type Versions struct {
	Version []string `xml:"version"`
}

type Plugins struct {
	Plugin []Plugin `xml:"plugin"`
}

type Plugin struct {
	Name       string `xml:"name,omitempty"`
	Prefix     string `xml:"prefix"`
	ArtifactID string `xml:"artifactId"`
}

// MergeMetadata merges the metadata of a bundle (local) into the metadata currently in the repository (remote, nil if
// there is none yet), like maven / gradle do on deploy: versions and plugins are added, latest / release are set to the
// deployed values and lastUpdated to now. Snapshot metadata replaces the remote one.
func MergeMetadata(remote []byte, local []byte, now time.Time) ([]byte, error) {
	var localMetadata Metadata
	if err := xml.Unmarshal(local, &localMetadata); err != nil {
		return nil, fmt.Errorf("failed to parse bundle metadata: %w", err)
	}
	if localMetadata.Versioning == nil && localMetadata.Plugins == nil {
		return nil, fmt.Errorf("unsupported metadata: neither versioning nor plugins")
	}

	result := localMetadata
	if len(bytes.TrimSpace(remote)) > 0 && !isSnapshotMetadata(localMetadata) {
		var remoteMetadata Metadata
		if err := xml.Unmarshal(remote, &remoteMetadata); err != nil {
			return nil, fmt.Errorf("failed to parse repository metadata: %w", err)
		}
		if remoteMetadata.GroupID != localMetadata.GroupID || remoteMetadata.ArtifactID != localMetadata.ArtifactID {
			return nil, fmt.Errorf("repository metadata is for %s:%s, bundle metadata for %s:%s", remoteMetadata.GroupID, remoteMetadata.ArtifactID, localMetadata.GroupID, localMetadata.ArtifactID)
		}
		result = remoteMetadata
		mergeVersioning(&result, localMetadata.Versioning)
		mergePlugins(&result, localMetadata.Plugins)
	}
	if result.Versioning != nil {
		result.Versioning.LastUpdated = now.UTC().Format(metadataTimestampLayout)
	}

	out, err := xml.MarshalIndent(result, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to encode metadata: %w", err)
	}
	return append([]byte(xml.Header), append(out, '\n')...), nil
}

func mergeVersioning(m *Metadata, local *Versioning) {
	if local == nil {
		return
	}
	if m.Versioning == nil {
		m.Versioning = &Versioning{}
	}
	if local.Latest != "" {
		m.Versioning.Latest = local.Latest
	}
	if local.Release != "" {
		m.Versioning.Release = local.Release
	}
	if local.Versions == nil {
		return
	}
	if m.Versioning.Versions == nil {
		m.Versioning.Versions = &Versions{}
	}
	for _, v := range local.Versions.Version {
		if !slices.Contains(m.Versioning.Versions.Version, v) {
			m.Versioning.Versions.Version = append(m.Versioning.Versions.Version, v)
		}
	}
}

func mergePlugins(m *Metadata, local *Plugins) {
	if local == nil {
		return
	}
	if m.Plugins == nil {
		m.Plugins = &Plugins{}
	}
	for _, p := range local.Plugin {
		if !slices.ContainsFunc(m.Plugins.Plugin, func(existing Plugin) bool { return existing.Prefix == p.Prefix }) {
			m.Plugins.Plugin = append(m.Plugins.Plugin, p)
		}
	}
}
