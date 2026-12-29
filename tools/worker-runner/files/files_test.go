package files

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type zipEntry struct {
	name    string
	mode    os.FileMode
	content string
}

// makeZip returns a base64-encoded zip archive containing the given entries.
func makeZip(t *testing.T, entries ...zipEntry) string {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range entries {
		hdr := &zip.FileHeader{Name: e.name, Method: zip.Store}
		hdr.SetMode(e.mode)
		fw, err := w.CreateHeader(hdr)
		require.NoError(t, err)
		if !e.mode.IsDir() {
			_, err = fw.Write([]byte(e.content))
			require.NoError(t, err)
		}
	}
	require.NoError(t, w.Close())
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func zipFile(path, content string) File {
	return File{Description: "zip", Path: path, Content: content, Encoding: "base64", Format: "zip"}
}

func plainFile(path, content string) File {
	return File{Description: "file", Path: path, Content: base64.StdEncoding.EncodeToString([]byte(content)), Encoding: "base64", Format: "file"}
}

// symlinkOrSkip creates a symlink, skipping the test if that isn't possible
// (e.g. on Windows without the privilege to create symlinks).
func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlinks: %v", err)
	}
}

func requireContent(t *testing.T, path, content string) {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, content, string(b))
}

func TestFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "greeting")

	file := File{
		Description: "greeting",
		Path:        path,
		Content:     "SGVsbG8sIFdvcmxk",
		Encoding:    "base64",
		Format:      "file",
	}

	err := file.extract()
	if assert.NoError(t, err) {
		bytes, err := os.ReadFile(path)
		if assert.NoError(t, err) {
			assert.Equal(t, "Hello, World", string(bytes))
		}
	}
}

func TestFileSubdir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "path", "to", "greeting")

	file := File{
		Description: "greeting",
		Path:        path,
		Content:     "SGVsbG8sIFdvcmxk",
		Encoding:    "base64",
		Format:      "file",
	}

	err := file.extract()
	if assert.NoError(t, err) {
		bytes, err := os.ReadFile(path)
		if assert.NoError(t, err) {
			assert.Equal(t, "Hello, World", string(bytes))
		}
	}
}

func TestZipSubdir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "path", "to", "unpack")

	file := File{
		Description: "stuff",
		Path:        path,
		// this is a ZIP file with `hi`, `dir/sub`, and `bye` in it.
		Content:  `UEsDBAoAAAAAACyz8063xRQTBAAAAAQAAAADABwAYnllVVQJAANTQzJdU0MyXXV4CwABBOkDAAAE6QMAAGJ5ZQpQSwMECgAAAAAAZrPzTu6a6r0EAAAABAAAAAcAHABkaXIvc3ViVVQJAAO/QzJdv0MyXXV4CwABBOkDAAAE6QMAAHN1YgpQSwMECgAAAAAAKrPzTnp6b+0DAAAAAwAAAAIAHABoaVVUCQADUEMyXVBDMl11eAsAAQTpAwAABOkDAABoaQpQSwECHgMKAAAAAAAss/NOt8UUEwQAAAAEAAAAAwAYAAAAAAABAAAAtIEAAAAAYnllVVQFAANTQzJddXgLAAEE6QMAAATpAwAAUEsBAh4DCgAAAAAAZrPzTu6a6r0EAAAABAAAAAcAGAAAAAAAAQAAALSBQQAAAGRpci9zdWJVVAUAA79DMl11eAsAAQTpAwAABOkDAABQSwECHgMKAAAAAAAqs/NOenpv7QMAAAADAAAAAgAYAAAAAAABAAAAtIGGAAAAaGlVVAUAA1BDMl11eAsAAQTpAwAABOkDAABQSwUGAAAAAAMAAwDeAAAAxQAAAAAA`,
		Encoding: "base64",
		Format:   "zip",
	}

	err := file.extract()
	if assert.NoError(t, err) {
		bytes, err := os.ReadFile(filepath.Join(path, "hi"))
		if assert.NoError(t, err) {
			assert.Equal(t, "hi\n", string(bytes))
		}
		bytes, err = os.ReadFile(filepath.Join(path, "bye"))
		if assert.NoError(t, err) {
			assert.Equal(t, "bye\n", string(bytes))
		}
		bytes, err = os.ReadFile(filepath.Join(path, "dir/sub"))
		if assert.NoError(t, err) {
			assert.Equal(t, "sub\n", string(bytes))
		}
	}
}

func TestFileIsPrivate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new", "sub", "greeting")
	require.NoError(t, ExtractAll([]File{plainFile(path, "hello")}))
	requireContent(t, path, "hello")
	requirePrivateFile(t, path)
	requirePrivateDir(t, filepath.Join(dir, "new"))
	requirePrivateDir(t, filepath.Join(dir, "new", "sub"))
}

func TestFileReplacesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "greeting")
	require.NoError(t, os.WriteFile(path, []byte("old content"), 0644))
	require.NoError(t, ExtractAll([]File{plainFile(path, "hello")}))
	requireContent(t, path, "hello")
	requirePrivateFile(t, path)
}

func TestFileReplacesSymlink(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "other")
	require.NoError(t, os.WriteFile(other, []byte("other content"), 0644))
	path := filepath.Join(dir, "greeting")
	symlinkOrSkip(t, other, path)

	require.NoError(t, ExtractAll([]File{plainFile(path, "hello")}))

	info, err := os.Lstat(path)
	require.NoError(t, err)
	require.True(t, info.Mode().IsRegular(), "symlink should have been replaced by a file")
	requireContent(t, path, "hello")
	requirePrivateFile(t, path)
	requireContent(t, other, "other content")
}

func TestFileUnderExistingFileFails(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "afile"), []byte("x"), 0644))
	require.Error(t, ExtractAll([]File{plainFile(filepath.Join(dir, "afile", "sub", "greeting"), "hello")}))
}

func TestFileWithoutPathFails(t *testing.T) {
	require.Error(t, ExtractAll([]File{plainFile("", "hello")}))
}

func TestZipIgnoresStoredModes(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "unpack")
	content := makeZip(t,
		zipEntry{name: "open/", mode: os.ModeDir | 0777},
		zipEntry{name: "open/script", mode: 0777, content: "#!/bin/sh\n"},
		zipEntry{name: "implicit/dir/data", mode: 0666, content: "data"},
	)
	require.NoError(t, ExtractAll([]File{zipFile(dest, content)}))

	requirePrivateDir(t, dest)
	requirePrivateDir(t, filepath.Join(dest, "open"))
	requirePrivateDir(t, filepath.Join(dest, "implicit"))
	requirePrivateDir(t, filepath.Join(dest, "implicit", "dir"))
	requireContent(t, filepath.Join(dest, "open", "script"), "#!/bin/sh\n")
	requirePrivateFile(t, filepath.Join(dest, "open", "script"))
	requireContent(t, filepath.Join(dest, "implicit", "dir", "data"), "data")
	requirePrivateFile(t, filepath.Join(dest, "implicit", "dir", "data"))
}

func TestZipReplacesExistingFileAndSymlink(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "unpack")
	require.NoError(t, os.Mkdir(dest, 0755))
	other := filepath.Join(dir, "other")
	require.NoError(t, os.WriteFile(other, []byte("other content"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dest, "existing"), []byte("old"), 0644))
	symlinkOrSkip(t, other, filepath.Join(dest, "link"))

	content := makeZip(t,
		zipEntry{name: "existing", mode: 0644, content: "new"},
		zipEntry{name: "link", mode: 0644, content: "replaced"},
	)
	require.NoError(t, ExtractAll([]File{zipFile(dest, content)}))

	requireContent(t, filepath.Join(dest, "existing"), "new")
	requirePrivateFile(t, filepath.Join(dest, "existing"))
	info, err := os.Lstat(filepath.Join(dest, "link"))
	require.NoError(t, err)
	require.True(t, info.Mode().IsRegular(), "symlink should have been replaced by a file")
	requireContent(t, filepath.Join(dest, "link"), "replaced")
	requireContent(t, other, "other content")
}

func TestZipRejectsPathsOutsideDest(t *testing.T) {
	for _, name := range []string{"../evil", "a/../../evil", "/abs/evil", "a/../../../evil"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			dest := filepath.Join(dir, "sub", "unpack")
			content := makeZip(t, zipEntry{name: name, mode: 0644, content: "evil"})
			require.Error(t, ExtractAll([]File{zipFile(dest, content)}))
			_, err := os.Stat(filepath.Join(dir, "sub", "evil"))
			require.ErrorIs(t, err, os.ErrNotExist)
			_, err = os.Stat(filepath.Join(dir, "evil"))
			require.ErrorIs(t, err, os.ErrNotExist)
		})
	}
}

func TestZipRejectsSymlinkedDirectory(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "unpack")
	outside := filepath.Join(dir, "outside")
	require.NoError(t, os.Mkdir(dest, 0755))
	require.NoError(t, os.Mkdir(outside, 0755))
	symlinkOrSkip(t, outside, filepath.Join(dest, "link"))

	for _, name := range []string{"link/file", "link/sub/file", "link/"} {
		t.Run(name, func(t *testing.T) {
			mode := os.FileMode(0644)
			if name[len(name)-1] == '/' {
				mode = os.ModeDir | 0755
			}
			content := makeZip(t, zipEntry{name: name, mode: mode, content: "x"})
			require.Error(t, ExtractAll([]File{zipFile(dest, content)}))
			entries, err := os.ReadDir(outside)
			require.NoError(t, err)
			require.Empty(t, entries)
		})
	}
}

func TestZipRejectsSymlinkEntry(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "unpack")
	content := makeZip(t, zipEntry{name: "link", mode: os.ModeSymlink | 0777, content: "/etc/passwd"})
	require.Error(t, ExtractAll([]File{zipFile(dest, content)}))
	_, err := os.Lstat(filepath.Join(dest, "link"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestZipRejectsSymlinkedDest(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(dir, "outside")
	require.NoError(t, os.Mkdir(outside, 0755))
	dest := filepath.Join(dir, "unpack")
	symlinkOrSkip(t, outside, dest)

	for _, d := range []string{dest, dest + string(os.PathSeparator)} {
		content := makeZip(t, zipEntry{name: "file", mode: 0644, content: "x"})
		require.Error(t, ExtractAll([]File{zipFile(d, content)}))
		entries, err := os.ReadDir(outside)
		require.NoError(t, err)
		require.Empty(t, entries)
	}
}

func TestZipCorruptEntryLeavesNothing(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "unpack")
	raw, err := base64.StdEncoding.DecodeString(makeZip(t, zipEntry{name: "file", mode: 0644, content: "hello, world"}))
	require.NoError(t, err)
	// corrupt the stored content, so that its checksum no longer matches
	i := bytes.Index(raw, []byte("hello, world"))
	require.GreaterOrEqual(t, i, 0)
	raw[i] = 'j'

	require.Error(t, ExtractAll([]File{zipFile(dest, base64.StdEncoding.EncodeToString(raw))}))
	entries, err := os.ReadDir(dest)
	require.NoError(t, err)
	require.Empty(t, entries, "no file or temporary file should be left behind")
}

func TestLongPath(t *testing.T) {
	dir := t.TempDir()
	long := dir
	for len(long) < 300 {
		long = filepath.Join(long, "a-fairly-long-directory-name")
	}
	path := filepath.Join(long, "greeting")
	require.NoError(t, ExtractAll([]File{plainFile(path, "hello")}))
	requireContent(t, path, "hello")
	requirePrivateFile(t, path)
	requirePrivateDir(t, long)

	dest := filepath.Join(long, "unpack")
	content := makeZip(t, zipEntry{name: "sub/file", mode: 0644, content: "x"})
	require.NoError(t, ExtractAll([]File{zipFile(dest, content)}))
	requireContent(t, filepath.Join(dest, "sub", "file"), "x")
	requirePrivateFile(t, filepath.Join(dest, "sub", "file"))
	requirePrivateDir(t, filepath.Join(dest, "sub"))
}
