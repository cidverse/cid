package changeloggenerate

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/cidverse/cid/pkg/builtin/builtinaction/changelog/changelogcommon"
	"github.com/cidverse/cid/pkg/builtin/builtinaction/common"
	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/go-vcs/vcsapi"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func testProjectData(t *testing.T, refName string, templates []string, commitLimit int) *actionsdk.ProjectExecutionContextV1Response {
	data := changelogcommon.TestProjectData()
	if refName != "" {
		data.Env["NCI_COMMIT_REF_NAME"] = refName
	}

	cfgMap := map[string]interface{}{}
	if templates != nil {
		cfgMap["templates"] = templates
	}
	if commitLimit > 0 {
		cfgMap["commit_limit"] = commitLimit
	}
	if len(cfgMap) > 0 {
		cfgJson, err := json.Marshal(cfgMap)
		if err != nil {
			t.Fatalf("failed to marshal test config: %v", err)
		}
		data.Config.Config = string(cfgJson)
	}

	return data
}

func testCommit() *actionsdk.VCSCommit {
	return &actionsdk.VCSCommit{
		HashShort:   "123456a",
		Hash:        "f7331a7bc3a0531cf8aa4c982d7fefefffcbe8bc",
		Message:     "feat: add cool new feature",
		Description: "",
		Author:      actionsdk.VCSAuthor{Name: "A Person", Email: "email@example.com"},
		Committer:   actionsdk.VCSAuthor{Name: "A Person", Email: "email@example.com"},
		Tags:        nil,
		AuthoredAt:  time.Now(),
		CommittedAt: time.Now(),
		Changes:     nil,
		Context:     nil,
	}
}

func TestResolvePreviousRelease(t *testing.T) {
	release := func(version, tag string) actionsdk.VCSRelease {
		return actionsdk.VCSRelease{
			Version: version,
			Ref:     vcsapi.VCSRef{Type: "tag", Value: tag},
		}
	}

	tests := []struct {
		name        string
		releases    []actionsdk.VCSRelease
		currentRef  string
		expected    actionsdk.VCSRelease
		expectFound bool
	}{
		{
			name: "stable tag with previous stable",
			releases: []actionsdk.VCSRelease{
				release("1.2.0", "v1.2.0"),
				release("1.1.0", "v1.1.0"),
				release("1.0.0", "v1.0.0"),
			},
			currentRef:  "v1.2.0",
			expected:    release("1.1.0", "v1.1.0"),
			expectFound: true,
		},
		{
			name: "prerelease tag with earlier prerelease",
			releases: []actionsdk.VCSRelease{
				release("1.2.0-rc.2", "v1.2.0-rc.2"),
				release("1.2.0-rc.1", "v1.2.0-rc.1"),
				release("1.1.0", "v1.1.0"),
			},
			currentRef:  "v1.2.0-rc.2",
			expected:    release("1.2.0-rc.1", "v1.2.0-rc.1"),
			expectFound: true,
		},
		{
			name: "prerelease tag after stable only",
			releases: []actionsdk.VCSRelease{
				release("1.2.0-rc.1", "v1.2.0-rc.1"),
				release("1.1.0", "v1.1.0"),
				release("1.0.0", "v1.0.0"),
			},
			currentRef:  "v1.2.0-rc.1",
			expected:    release("1.1.0", "v1.1.0"),
			expectFound: true,
		},
		{
			name: "branch ref with stable releases",
			releases: []actionsdk.VCSRelease{
				release("1.0.0", "v1.0.0"),
				release("1.1.0", "v1.1.0"),
			},
			currentRef:  "main",
			expected:    release("1.1.0", "v1.1.0"),
			expectFound: true,
		},
		{
			name: "branch ref with only prereleases",
			releases: []actionsdk.VCSRelease{
				release("1.2.0-rc.1", "v1.2.0-rc.1"),
			},
			currentRef:  "main",
			expected:    release("1.2.0-rc.1", "v1.2.0-rc.1"),
			expectFound: true,
		},
		{
			name:        "no releases at all",
			releases:    []actionsdk.VCSRelease{},
			currentRef:  "v1.0.0",
			expectFound: false,
		},
		{
			name: "unordered release input",
			releases: []actionsdk.VCSRelease{
				release("1.0.0", "v1.0.0"),
				release("1.2.0", "v1.2.0"),
				release("1.1.0", "v1.1.0"),
			},
			currentRef:  "v1.2.0",
			expected:    release("1.1.0", "v1.1.0"),
			expectFound: true,
		},
		{
			name: "current tag lower than all releases",
			releases: []actionsdk.VCSRelease{
				release("1.0.0", "v1.0.0"),
				release("1.1.0", "v1.1.0"),
			},
			currentRef:  "v1.0.0",
			expectFound: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, found := resolvePreviousRelease(tt.releases, tt.currentRef)
			assert.Equal(t, tt.expectFound, found)
			if tt.expectFound {
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

func TestChangelogGenerateWithPreviousRelease(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ProjectExecutionContextV1").Return(testProjectData(t, "", nil, 0), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.ReleaseAttestationQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.MalwareScanReportQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("VCSReleasesV1", actionsdk.VCSReleasesRequest{}).Return([]actionsdk.VCSRelease{
		{
			Version: "1.2.0",
			Ref:     vcsapi.VCSRef{Type: "tag", Value: "v1.2.0"},
		},
		{
			Version: "1.1.0",
			Ref:     vcsapi.VCSRef{Type: "tag", Value: "v1.1.0"},
		},
		{
			Version: "1.0.0",
			Ref:     vcsapi.VCSRef{Type: "tag", Value: "v1.0.0"},
		},
	}, nil)
	sdk.On("VCSTagsV1").Return([]actionsdk.VCSTag{
		{RefType: "tag", Value: "v1.2.0"},
		{RefType: "tag", Value: "v1.1.0"},
		{RefType: "tag", Value: "v1.0.0"},
	}, nil)
	sdk.On("VCSCommitsV1", actionsdk.VCSCommitsRequest{
		FromHash: "hash/abcdef123456",
		ToHash:   "tag/v1.1.0",
		Limit:    1000,
	}).Return([]*actionsdk.VCSCommit{
		testCommit(),
	}, nil)
	sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{
		File:    "github.changelog",
		Content: "## Features\n- add cool new feature\n\n",
		Type:    "changelog",
	}).Return("", "", nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestChangelogGenerateBranchRun(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ProjectExecutionContextV1").Return(testProjectData(t, "main", []string{"discord.changelog"}, 0), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.ReleaseAttestationQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.MalwareScanReportQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("VCSReleasesV1", actionsdk.VCSReleasesRequest{}).Return([]actionsdk.VCSRelease{
		{
			Version: "1.1.0",
			Ref:     vcsapi.VCSRef{Type: "tag", Value: "v1.1.0"},
		},
		{
			Version: "1.0.0",
			Ref:     vcsapi.VCSRef{Type: "tag", Value: "v1.0.0"},
		},
	}, nil)
	sdk.On("VCSTagsV1").Return([]actionsdk.VCSTag{
		{RefType: "tag", Value: "v1.1.0"},
		{RefType: "tag", Value: "v1.0.0"},
	}, nil)
	sdk.On("VCSCommitsV1", actionsdk.VCSCommitsRequest{
		FromHash: "hash/abcdef123456",
		ToHash:   "tag/v1.1.0",
		Limit:    1000,
	}).Return([]*actionsdk.VCSCommit{
		testCommit(),
	}, nil)
	sdk.On("ArtifactUploadV1", mock.MatchedBy(func(request actionsdk.ArtifactUploadRequest) bool {
		return request.File == "discord.changelog" && strings.Contains(request.Content, "***main***")
	})).Return("", "", nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestChangelogGenerateFirstRelease(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ProjectExecutionContextV1").Return(testProjectData(t, "", nil, 0), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.ReleaseAttestationQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.MalwareScanReportQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("VCSReleasesV1", actionsdk.VCSReleasesRequest{}).Return([]actionsdk.VCSRelease{}, nil)
	sdk.On("VCSCommitsV1", actionsdk.VCSCommitsRequest{
		FromHash: "hash/abcdef123456",
		ToHash:   "",
		Limit:    1000,
	}).Return([]*actionsdk.VCSCommit{
		testCommit(),
	}, nil)
	sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{
		File:    "github.changelog",
		Content: "## Features\n- add cool new feature\n\n",
		Type:    "changelog",
	}).Return("", "", nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestChangelogGenerateMissingPreviousTag(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ProjectExecutionContextV1").Return(testProjectData(t, "", nil, 0), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.ReleaseAttestationQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.MalwareScanReportQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("VCSReleasesV1", actionsdk.VCSReleasesRequest{}).Return([]actionsdk.VCSRelease{
		{
			Version: "1.2.0",
			Ref:     vcsapi.VCSRef{Type: "tag", Value: "v1.2.0"},
		},
		{
			Version: "1.1.0",
			Ref:     vcsapi.VCSRef{Type: "tag", Value: "v1.1.0"},
		},
	}, nil)
	sdk.On("VCSTagsV1").Return([]actionsdk.VCSTag{
		{RefType: "tag", Value: "v1.2.0"},
	}, nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "v1.1.0")
}

func TestChangelogGenerateCommitLimit(t *testing.T) {
	actionsdk.JoinSeparator = "/"
	sdk := actionsdk.NewMockSDKClient(t)

	var logMessages []string
	sdk.On("LogV1", mock.MatchedBy(func(request actionsdk.LogV1Request) bool {
		logMessages = append(logMessages, request.Message)
		return true
	})).Return(nil)

	sdk.On("ProjectExecutionContextV1").Return(testProjectData(t, "", nil, 250), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.ReleaseAttestationQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.MalwareScanReportQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("VCSReleasesV1", actionsdk.VCSReleasesRequest{}).Return([]actionsdk.VCSRelease{
		{
			Version: "1.1.0",
			Ref:     vcsapi.VCSRef{Type: "tag", Value: "v1.1.0"},
		},
	}, nil)
	sdk.On("VCSTagsV1").Return([]actionsdk.VCSTag{
		{RefType: "tag", Value: "v1.1.0"},
	}, nil)

	commits := make([]*actionsdk.VCSCommit, 250)
	for i := range commits {
		commits[i] = testCommit()
	}
	sdk.On("VCSCommitsV1", actionsdk.VCSCommitsRequest{
		FromHash: "hash/abcdef123456",
		ToHash:   "tag/v1.1.0",
		Limit:    250,
	}).Return(commits, nil)
	sdk.On("ArtifactUploadV1", mock.Anything).Return("", "", nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)

	assert.Contains(t, logMessages, "commit limit reached, changelog may be truncated")
}

func TestChangelogGenerateDefaultCommitLimit(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ProjectExecutionContextV1").Return(testProjectData(t, "", nil, 0), nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.ReleaseAttestationQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.MalwareScanReportQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("VCSReleasesV1", actionsdk.VCSReleasesRequest{}).Return([]actionsdk.VCSRelease{
		{
			Version: "1.1.0",
			Ref:     vcsapi.VCSRef{Type: "tag", Value: "v1.1.0"},
		},
	}, nil)
	sdk.On("VCSTagsV1").Return([]actionsdk.VCSTag{
		{RefType: "tag", Value: "v1.1.0"},
	}, nil)
	sdk.On("VCSCommitsV1", actionsdk.VCSCommitsRequest{
		FromHash: "hash/abcdef123456",
		ToHash:   "tag/v1.1.0",
		Limit:    1000,
	}).Return([]*actionsdk.VCSCommit{
		testCommit(),
	}, nil)
	sdk.On("ArtifactUploadV1", mock.Anything).Return("", "", nil)

	action := Action{Sdk: sdk}
	err := action.Execute()
	assert.NoError(t, err)
}

func TestChangelogGenerateMalwareScans(t *testing.T) {
	sdk := common.TestSetup(t)
	sdk.On("ProjectExecutionContextV1").Return(testProjectData(t, "", []string{"github.changelog", "discord.changelog"}, 0), nil)
	sdk.On("VCSReleasesV1", actionsdk.VCSReleasesRequest{}).Return([]actionsdk.VCSRelease{}, nil)
	sdk.On("VCSCommitsV1", actionsdk.VCSCommitsRequest{
		FromHash: "hash/abcdef123456",
		ToHash:   "",
		Limit:    1000,
	}).Return([]*actionsdk.VCSCommit{
		testCommit(),
	}, nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.ReleaseAttestationQuery}).Return([]*actionsdk.Artifact{}, nil).Maybe()
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.MalwareScanReportQuery}).Return([]*actionsdk.Artifact{
		{ArtifactID: "root|report|virustotal.malware-scan.json", Module: "root", Name: "virustotal.malware-scan.json", Type: "report", Format: "malware-scan"},
		{ArtifactID: "root|report|clamav.malware-scan.json", Module: "root", Name: "clamav.malware-scan.json", Type: "report", Format: "malware-scan"},
	}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "root|report|virustotal.malware-scan.json"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{
		Bytes: []byte(`{"scanner":{"id":"virustotal","name":"VirusTotal"},"scanned_at":"2026-12-11T10:00:00Z","results":[{"name":"linux_amd64","sha256":"abc","verdict":"suspicious","link":"https://www.virustotal.com/gui/file/abc","stats":{"malicious":1,"undetected":70}}]}`),
	}, nil)
	sdk.On("ArtifactDownloadByteArrayV1", actionsdk.ArtifactDownloadByteArrayRequest{ID: "root|report|clamav.malware-scan.json"}).Return(&actionsdk.ArtifactDownloadByteArrayResult{
		Bytes: []byte(`{"scanner":{"id":"clamav","name":"ClamAV"},"scanned_at":"2026-12-11T10:00:00Z","results":[{"name":"linux_amd64","sha256":"abc","verdict":"clean"}]}`),
	}, nil)
	sdk.On("ArtifactUploadV1", actionsdk.ArtifactUploadRequest{
		File: "github.changelog",
		Content: "## Features\n- add cool new feature\n\n" +
			"\n## Malware Scans\n" +
			"\n### ClamAV\n\nResult at release time (2026-12-11).\n\n" +
			"| File | SHA-256 | Result |\n| --- | --- | --- |\n" +
			"| `linux_amd64` | `abc` | clean |\n" +
			"\n### VirusTotal\n\nLinks show the current analysis; results can change over time.\n\n" +
			"| File | SHA-256 | Result |\n| --- | --- | --- |\n" +
			"| `linux_amd64` | `abc` | [analysis](https://www.virustotal.com/gui/file/abc) |\n",
		Type: "changelog",
	}).Return("", "", nil)
	sdk.On("ArtifactUploadV1", mock.MatchedBy(func(request actionsdk.ArtifactUploadRequest) bool {
		return request.File == "discord.changelog" &&
			strings.Contains(request.Content, "**VirusTotal** (current analysis, results can change over time)\n- [linux_amd64](<https://www.virustotal.com/gui/file/abc>)\n") &&
			strings.Contains(request.Content, "**ClamAV** (result at release time)\n- linux_amd64: clean\n")
	})).Return("", "", nil)

	action := Action{Sdk: sdk}
	assert.NoError(t, action.Execute())
}

func TestChangelogGenerateVerification(t *testing.T) {
	data := testProjectData(t, "", []string{"github.changelog", "gitlab.changelog"}, 0)
	data.Env["NCI_REPOSITORY_PROJECT_URL"] = "https://github.com/cidverse/cid"

	sdk := common.TestSetup(t)
	sdk.On("ProjectExecutionContextV1").Return(data, nil)
	sdk.On("VCSReleasesV1", actionsdk.VCSReleasesRequest{}).Return([]actionsdk.VCSRelease{}, nil)
	sdk.On("VCSCommitsV1", mock.Anything).Return([]*actionsdk.VCSCommit{testCommit()}, nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.MalwareScanReportQuery}).Return([]*actionsdk.Artifact{}, nil)
	sdk.On("ArtifactListV1", actionsdk.ArtifactListRequest{Query: common.ReleaseAttestationQuery}).Return([]*actionsdk.Artifact{
		{ArtifactID: "root|signature|release.intoto.sigstore.json", Module: "root", Name: common.ReleaseAttestationFileName, Type: "signature", Format: "sigstore"},
	}, nil)
	uploads := map[string]string{}
	sdk.On("ArtifactUploadV1", mock.Anything).Run(func(args mock.Arguments) {
		request := args.Get(0).(actionsdk.ArtifactUploadRequest)
		uploads[request.File] = request.Content
	}).Return("", "", nil)

	action := Action{Sdk: sdk}
	require.NoError(t, action.Execute())

	github := uploads["github.changelog"]
	assert.Contains(t, github, "\n\n## Verify Release Assets\n")
	assert.Contains(t, github, "gh attestation verify <file> --repo cidverse/cid\n")
	assert.Contains(t, github, "--bundle release.intoto.sigstore.json \\\n")
	assert.NotContains(t, github, "--new-bundle-format")
	assert.Contains(t, github, `--certificate-identity-regexp '^https://github\.com/cidverse/cid/'`)
	assert.Contains(t, github, "--certificate-oidc-issuer https://token.actions.githubusercontent.com")

	// the gitlab template only suggests cosign
	assert.Contains(t, uploads["gitlab.changelog"], "cosign verify-blob-attestation")
	assert.NotContains(t, uploads["gitlab.changelog"], "gh attestation verify")
}
