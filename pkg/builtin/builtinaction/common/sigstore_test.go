package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSigstoreSignRelease(t *testing.T) {
	github := "https://github.com/cidverse/cid.git"
	gitlab := "https://gitlab.com/cidverse/cid.git"

	assert.True(t, SigstoreSignRelease(map[string]string{"NCI_COMMIT_REF_TYPE": "tag", "NCI_REPOSITORY_REMOTE": github}))
	assert.True(t, SigstoreSignRelease(map[string]string{"NCI_COMMIT_REF_TYPE": "tag", "NCI_REPOSITORY_REMOTE": gitlab}))
	// snapshots
	assert.False(t, SigstoreSignRelease(map[string]string{"NCI_COMMIT_REF_TYPE": "branch", "NCI_REPOSITORY_REMOTE": github}))
	// public fulcio doesn't trust self-hosted instances
	assert.False(t, SigstoreSignRelease(map[string]string{"NCI_COMMIT_REF_TYPE": "tag", "NCI_REPOSITORY_REMOTE": "https://gitlab.example.com/a/b.git"}))
	// opt-out
	assert.False(t, SigstoreSignRelease(map[string]string{"NCI_COMMIT_REF_TYPE": "tag", "NCI_REPOSITORY_REMOTE": gitlab, "CID_SIGSTORE_SIGN": "false"}))
	// GitLab CI jobs use a remote with credentials
	assert.True(t, SigstoreSignRelease(map[string]string{"NCI_COMMIT_REF_TYPE": "tag", "NCI_REPOSITORY_REMOTE": "https://gitlab-ci-token:secret@gitlab.com/cidverse/test-library-java-gradle.git"}))
	assert.True(t, SigstoreSignRelease(map[string]string{"NCI_COMMIT_REF_TYPE": "tag", "NCI_REPOSITORY_REMOTE": "git@github.com:cidverse/cid.git"}))
	assert.False(t, SigstoreSignRelease(map[string]string{"NCI_COMMIT_REF_TYPE": "tag", "NCI_REPOSITORY_REMOTE": "https://gitlab.com.evil.example/a/b.git"}))
	assert.False(t, SigstoreSignRelease(map[string]string{"NCI_COMMIT_REF_TYPE": "tag", "NCI_REPOSITORY_REMOTE": "local"}))
}

func TestSigstoreJavaEnv(t *testing.T) {
	// gitlab: job id token
	assert.Equal(t, map[string]string{"SIGSTORE_JAVA_ID_TOKEN": "id-token"}, SigstoreJavaEnv(map[string]string{"SIGSTORE_ID_TOKEN": "id-token"}))
	// github: sigstore-java requests the token itself
	assert.Equal(t, map[string]string{"GITHUB_ACTIONS": "true"}, SigstoreJavaEnv(map[string]string{"ACTIONS_ID_TOKEN_REQUEST_URL": "https://x", "ACTIONS_ID_TOKEN_REQUEST_TOKEN": "t"}))
	// no identity
	assert.Empty(t, SigstoreJavaEnv(map[string]string{}))
}
