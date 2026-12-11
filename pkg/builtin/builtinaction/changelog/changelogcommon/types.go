package changelogcommon

import (
	"embed"
	"time"

	"github.com/cidverse/cid/pkg/core/actionsdk"
	"github.com/cidverse/cid/pkg/lib/malwarescan"
)

//go:embed templates/*
var TemplateFS embed.FS

type TemplateData struct {
	ProjectName  string
	ProjectURL   string
	Version      string
	ReleaseDate  time.Time
	Commits      []*actionsdk.VCSCommit
	CommitGroups map[string][]*actionsdk.VCSCommit
	NoteGroups   map[string][]string
	Contributors map[string]ContributorData
	// MalwareScans are the malware scan reports of the release binaries, one per scanner, empty when no scanner ran
	MalwareScans []malwarescan.Report
	// Verification describes how to verify the release assets, nil without release attestation
	Verification *ReleaseVerification
}

// ReleaseVerification holds the values of the release asset verification commands (gh / cosign).
type ReleaseVerification struct {
	// Bundle is the file name of the release attestation
	Bundle string
	// Repository is the project path (`owner/repo`)
	Repository string
	// GitHub is set on github.com, where the attestation is also stored as GitHub artifact attestation
	GitHub                    bool
	CertificateIdentityRegexp string
	CertificateOIDCIssuer     string
}

type ContributorData struct {
	Name    string
	Email   string
	Commits int
}

type Config struct {
	Templates     []string          `yaml:"templates"`
	CommitPattern []string          `yaml:"commit_pattern"`
	TitleMaps     map[string]string `yaml:"title_maps"`
	NoteKeywords  []NoteKeyword     `yaml:"note_keywords"`
	IssuePrefix   string            `yaml:"issue_prefix"`
}

type NoteKeyword struct {
	Keyword string `json:"keyword" yaml:"keyword"`
	Title   string `json:"title"   yaml:"title"`
}
