package sigstore

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// SearchURL is the Rekor search UI of the public-good instance.
const SearchURL = "https://search.sigstore.dev/"

// TransparencyLogEntry is a Rekor entry recorded in a Sigstore bundle.
type TransparencyLogEntry struct {
	LogIndex       int64  // index in the log (rekor v2: in the log shard)
	IntegratedTime int64  // unix time the entry was integrated (rekor v1 only, 0 for rekor v2)
	Kind           string // entry kind, e.g. dsse
	KindVersion    string // entry kind version, e.g. 0.0.1
	SearchURL      string // link to the entry on search.sigstore.dev (rekor v1 only, empty for rekor v2)
}

// TransparencyLogEntries returns the Rekor entries recorded in a Sigstore bundle (JSON).
func TransparencyLogEntries(bundle []byte) ([]TransparencyLogEntry, error) {
	var b struct {
		VerificationMaterial struct {
			TlogEntries []struct {
				LogIndex    json.RawMessage `json:"logIndex"`
				KindVersion struct {
					Kind    string `json:"kind"`
					Version string `json:"version"`
				} `json:"kindVersion"`
				IntegratedTime   json.RawMessage `json:"integratedTime"`
				InclusionPromise *struct{}       `json:"inclusionPromise"`
			} `json:"tlogEntries"`
		} `json:"verificationMaterial"`
	}
	if err := json.Unmarshal(bundle, &b); err != nil {
		return nil, fmt.Errorf("invalid sigstore bundle: %w", err)
	}

	entries := make([]TransparencyLogEntry, 0, len(b.VerificationMaterial.TlogEntries))
	for _, e := range b.VerificationMaterial.TlogEntries {
		logIndex, err := protoInt64(e.LogIndex)
		if err != nil {
			return nil, fmt.Errorf("invalid tlog entry logIndex: %w", err)
		}
		integratedTime, err := protoInt64(e.IntegratedTime)
		if err != nil {
			return nil, fmt.Errorf("invalid tlog entry integratedTime: %w", err)
		}

		entry := TransparencyLogEntry{
			LogIndex:       logIndex,
			IntegratedTime: integratedTime,
			Kind:           e.KindVersion.Kind,
			KindVersion:    e.KindVersion.Version,
		}
		// rekor v1 entries carry an inclusion promise (SET), rekor v2 entries don't. search.sigstore.dev looks up the
		// global rekor v1 log index, a rekor v2 index is only unique within its shard.
		if e.InclusionPromise != nil {
			entry.SearchURL = SearchURL + "?logIndex=" + strconv.FormatInt(logIndex, 10)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// protoInt64 parses a protojson int64, which is encoded as JSON string (numbers are accepted too).
func protoInt64(raw json.RawMessage) (int64, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, nil
	}
	return strconv.ParseInt(strings.Trim(string(raw), `"`), 10, 64)
}
