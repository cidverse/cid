package sigstore

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransparencyLogEntriesRekorV1(t *testing.T) {
	bundle := `{
		"mediaType": "application/vnd.dev.sigstore.bundle.v0.3+json",
		"verificationMaterial": {
			"tlogEntries": [{
				"logIndex": "4164619640",
				"logId": {"keyId": "wNI9atQGlz+VWfO6LRygH4QUfY/8W4RFwiT5i5WRgB0="},
				"kindVersion": {"kind": "dsse", "version": "0.0.1"},
				"integratedTime": "1764345600",
				"inclusionPromise": {"signedEntryTimestamp": "MEUCIQ=="},
				"inclusionProof": {"logIndex": "42704285378", "treeSize": "42704285379"}
			}]
		}
	}`

	entries, err := TransparencyLogEntries([]byte(bundle))
	require.NoError(t, err)
	assert.Equal(t, []TransparencyLogEntry{{
		LogIndex:       4164619640,
		IntegratedTime: 1764345600,
		Kind:           "dsse",
		KindVersion:    "0.0.1",
		SearchURL:      "https://search.sigstore.dev/?logIndex=4164619640",
	}}, entries)
}

func TestTransparencyLogEntriesRekorV2(t *testing.T) {
	bundle := `{
		"verificationMaterial": {
			"tlogEntries": [{
				"logIndex": "123",
				"kindVersion": {"kind": "dsse", "version": "0.0.2"},
				"inclusionProof": {"logIndex": "123", "treeSize": "124"}
			}]
		}
	}`

	entries, err := TransparencyLogEntries([]byte(bundle))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, int64(123), entries[0].LogIndex)
	assert.Zero(t, entries[0].IntegratedTime)
	assert.Empty(t, entries[0].SearchURL, "a rekor v2 shard index can't be looked up on search.sigstore.dev")
}

func TestTransparencyLogEntriesNone(t *testing.T) {
	entries, err := TransparencyLogEntries([]byte(`{"verificationMaterial": {}}`))
	require.NoError(t, err)
	assert.Empty(t, entries)

	_, err = TransparencyLogEntries([]byte(`not json`))
	assert.Error(t, err)
}
