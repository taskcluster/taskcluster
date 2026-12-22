package perms

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var writers = map[string]func(string, []byte) error{
	"WritePrivateFile":           WritePrivateFile,
	"WritePrivateFileForService": WritePrivateFileForService,
	"CopyToPrivateFileForService": func(filename string, content []byte) error {
		return CopyToPrivateFileForService(filename, bytes.NewReader(content))
	},
}

// A reader that opened the file before it was rewritten must not see the new
// content through its existing handle.
func TestWriteDoesNotReachExistingReaders(t *testing.T) {
	// on Windows, the open handle may stop the file being replaced at all
	defer func(delays []time.Duration) { renameRetryDelays = delays }(renameRetryDelays)
	renameRetryDelays = []time.Duration{10 * time.Millisecond}

	for name, write := range writers {
		t.Run(name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "file")
			require.NoError(t, os.WriteFile(filename, []byte("old"), 0644))
			reader := openForReading(t, filename)
			defer reader.Close()

			err := write(filename, []byte("new content"))

			_, seekErr := reader.Seek(0, io.SeekStart)
			require.NoError(t, seekErr)
			seen, readErr := io.ReadAll(reader)
			require.NoError(t, readErr)
			require.Equal(t, "old", string(seen), "existing handle saw the new content")

			content, readErr := os.ReadFile(filename)
			require.NoError(t, readErr)
			if err != nil {
				// the platform refused to replace a file that is open; that's
				// fine as long as nothing was written to it
				require.Equal(t, "old", string(content))
			} else {
				require.Equal(t, "new content", string(content))
			}
		})
	}
}

func TestWriteLeavesNoTempFile(t *testing.T) {
	for name, write := range writers {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			filename := filepath.Join(dir, "file")
			require.NoError(t, os.WriteFile(filename, []byte("old"), 0644))
			require.NoError(t, write(filename, []byte("new")))
			require.NoError(t, write(filename, []byte("newer")))

			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			require.Len(t, entries, 1)
			require.Equal(t, "file", entries[0].Name())
		})
	}
}

func TestCreatePrivateRefusesExistingFile(t *testing.T) {
	for _, forService := range []bool{false, true} {
		filename := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(filename, []byte("old"), 0644))
		f, err := createPrivate(filename, forService)
		if err == nil {
			f.Close()
		}
		require.Error(t, err)
	}
}

func TestMkdirPrivateForServiceRefusesExisting(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file"), []byte("x"), 0600))
	require.ErrorIs(t, MkdirPrivateForService(filepath.Join(dir, "file")), os.ErrExist)
	require.NoError(t, os.Mkdir(filepath.Join(dir, "dir"), 0755))
	require.ErrorIs(t, MkdirPrivateForService(filepath.Join(dir, "dir")), os.ErrExist)
}
