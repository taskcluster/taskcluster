package fileutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreatePrivateRefusesExistingPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatalf("Could not create %v: %v", path, err)
	}
	f, err := createPrivate(path)
	if err == nil {
		f.Close()
		t.Fatalf("createPrivate(%v) succeeded although the file already existed", path)
	}
}

func TestCreatePrivateIsPrivateBeforeAnyWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new")
	f, err := createPrivate(path)
	if err != nil {
		t.Fatalf("Could not create %v: %v", path, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Could not close %v: %v", path, err)
	}
	assertPrivate(t, path)
}

func TestWritePrivateFileReplacesExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "next-task-user.json")
	makeReadableByEveryone(t, path, []byte("old content, longer than the new"))

	if err := WritePrivateFile(path, []byte("new")); err != nil {
		t.Fatalf("Could not write %v: %v", path, err)
	}

	assertPrivate(t, path)
	assertContent(t, path, "new")
	assertOnlyFile(t, dir, "next-task-user.json")
}

func TestWriteToPrivateFileAsJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "next-task-user.json")
	makeReadableByEveryone(t, path, []byte("old"))

	obj := map[string]string{"name": "task_1", "password": "p"}
	if err := WriteToPrivateFileAsJSON(obj, path); err != nil {
		t.Fatalf("Could not write %v: %v", path, err)
	}

	assertPrivate(t, path)
	assertContent(t, path, "{\n  \"name\": \"task_1\",\n  \"password\": \"p\"\n}\n")
	assertOnlyFile(t, dir, "next-task-user.json")
}

func TestCopyToPrivateFile(t *testing.T) {
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "next-task-user.json")
	if err := os.WriteFile(src, []byte("credentials"), 0600); err != nil {
		t.Fatalf("Could not create %v: %v", src, err)
	}
	dir := t.TempDir()
	dst := filepath.Join(dir, "current-task-user.json")
	makeReadableByEveryone(t, dst, []byte("old"))

	if err := CopyToPrivateFile(dst, src); err != nil {
		t.Fatalf("Could not copy %v to %v: %v", src, dst, err)
	}

	assertPrivate(t, dst)
	assertContent(t, dst, "credentials")
	assertOnlyFile(t, dir, "current-task-user.json")
}

func assertContent(t *testing.T, path, expected string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("Could not read %v: %v", path, err)
	}
	if string(content) != expected {
		t.Errorf("%v contains %q, expected %q", path, content, expected)
	}
}

func assertOnlyFile(t *testing.T, dir, name string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("Could not read directory %v: %v", dir, err)
	}
	if len(entries) != 1 || entries[0].Name() != name {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("Directory %v contains %v, expected only %v", dir, names, name)
	}
}
