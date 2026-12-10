package builtin

import (
	"archive/tar"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTarCreate checks the layout GitHub Pages expects (like tar --dereference --directory <dir> .)
func TestTarCreate(t *testing.T) {
	dir := t.TempDir()
	site := filepath.Join(dir, "site")
	require.NoError(t, os.MkdirAll(filepath.Join(site, "css"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(site, "index.html"), []byte("<html></html>"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(site, "css", "main.css"), []byte("body{}"), 0o644))
	require.NoError(t, os.Symlink("index.html", filepath.Join(site, "home.html")))

	archive := filepath.Join(dir, "artifact.tar")
	require.NoError(t, ActionSDK{}.TARCreateV1(site, archive))

	f, err := os.Open(archive)
	require.NoError(t, err)
	defer f.Close()

	entries := map[string]*tar.Header{}
	tr := tar.NewReader(f)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		entries[h.Name] = h
	}

	assert.ElementsMatch(t, []string{"./", "./css/", "./css/main.css", "./home.html", "./index.html"}, tarEntryNames(entries))
	assert.Equal(t, byte(tar.TypeDir), entries["./css/"].Typeflag)
	assert.Equal(t, byte(tar.TypeReg), entries["./home.html"].Typeflag) // dereferenced
	assert.Equal(t, int64(len("<html></html>")), entries["./home.html"].Size)
	assert.Equal(t, int64(0o644), entries["./index.html"].Mode&0o777)
	assert.False(t, entries["./index.html"].ModTime.IsZero())
}

func tarEntryNames(m map[string]*tar.Header) []string {
	result := make([]string, 0, len(m))
	for k := range m {
		result = append(result, k)
	}
	return result
}
