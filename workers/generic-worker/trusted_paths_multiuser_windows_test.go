package main

import (
	"path/filepath"
	"testing"
)

// On Windows, a program configured without its extension is the file that
// running it starts, found through PATHEXT.
func TestTrustedPathsProgramWithoutExtension(t *testing.T) {
	wt := newWorkerTree(t)
	exe := filepath.Join(wt.root, "bin", "livelog-noext.exe")
	if err := writePrivateFile(exe, []byte("x"), false); err != nil {
		t.Fatal(err)
	}
	wt.config.LiveLogExecutable = filepath.Join(wt.root, "bin", "livelog-noext")
	if err := wt.check(); err != nil {
		t.Fatalf("Expected %v to be found and pass, but got: %v", exe, err)
	}
	makeWritableByOthers(t, exe)
	wantUntrusted(t, wt.check(), exe)
}
