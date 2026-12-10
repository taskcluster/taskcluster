//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mcuadros/go-defaults"
)

// writeProgram creates an executable shell script with the given name in
// dir, which prints output.
func writeProgram(t *testing.T, dir, name, output string) string {
	t.Helper()
	program := filepath.Join(dir, name)
	if err := os.WriteFile(program, []byte("#!/bin/sh\necho "+output+"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	// os.WriteFile applies the umask
	if err := os.Chmod(program, 0755); err != nil {
		t.Fatal(err)
	}
	return program
}

func TestLookPath(t *testing.T) {
	dir := t.TempDir()
	program := writeProgram(t, dir, "gw-lookpath-probe", "hello")
	if err := os.WriteFile(filepath.Join(dir, "not-executable"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		path string
		want lookPathResult
	}{
		{"gw-lookpath-probe", "/nonexistent:" + dir, lookPathResult{Path: []byte(program)}},
		{"gw-lookpath-probe", "/nonexistent", lookPathResult{Error: "not-found"}},
		{"not-executable", dir, lookPathResult{Error: "not-found"}},
		{"gw-lookpath-probe", ".", lookPathResult{Path: []byte("gw-lookpath-probe"), Error: "dot"}},
	} {
		t.Run(tc.name+" in "+tc.path, func(t *testing.T) {
			t.Chdir(dir)
			t.Setenv("PATH", tc.path)
			var out bytes.Buffer
			if err := lookPath(strings.NewReader(tc.name), &out); err != nil {
				t.Fatal(err)
			}
			var got lookPathResult
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Path, tc.want.Path) || got.Error != tc.want.Error {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

// A path that is not valid UTF-8 is returned unchanged.
func TestLookPathNonUTF8Name(t *testing.T) {
	dir := t.TempDir()
	name := "gw-lookpath-\xff\xfe"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Skipf("file system does not allow non-UTF-8 file names: %v", err)
	}
	if err := os.Chmod(filepath.Join(dir, name), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	var out bytes.Buffer
	if err := lookPath(strings.NewReader(name), &out); err != nil {
		t.Fatal(err)
	}
	var got lookPathResult
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, name); string(got.Path) != want || got.Error != "" {
		t.Fatalf("got %#v, want path %q", got, want)
	}
}

func TestLookPathRejectsLongName(t *testing.T) {
	var out bytes.Buffer
	if err := lookPath(strings.NewReader(strings.Repeat("a", 1<<16+1)), &out); err == nil {
		t.Fatalf("expected an error for a name longer than 64 KiB, got output %q", out.String())
	}
}

// A program named without a '/' is looked up in the task's PATH, so with
// PATH=/nonexistent a bare `ls` is not found, with the same error as before.
func TestBareCommandNotInTaskPATHFailsTask(t *testing.T) {
	setup(t)
	payload := GenericWorkerPayload{
		Command:    [][]string{{"ls", "-d", "/"}},
		Env:        map[string]string{"PATH": "/nonexistent"},
		MaxRunTime: 30,
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)

	_ = submitAndAssert(t, td, payload, "failed", "failed")

	if logtext := LogText(t); !strings.Contains(logtext, `exec: "ls": executable file not found in $PATH`) {
		t.Fatalf("Expected log to say ls was not found, but it doesn't:\n%v", logtext)
	}
}

// A program named by its path does not depend on the task's PATH.
func TestCommandWithPathIgnoresTaskPATH(t *testing.T) {
	setup(t)
	payload := GenericWorkerPayload{
		Command:    [][]string{{"/bin/ls", "-d", "/"}},
		Env:        map[string]string{"PATH": "/nonexistent"},
		MaxRunTime: 30,
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)

	_ = submitAndAssert(t, td, payload, "completed", "completed")
}

// A program named without a '/' is found in a directory that is only on the
// task's PATH, not the worker's.
func TestBareCommandFoundInTaskPATH(t *testing.T) {
	setup(t)
	binDir := worldWritableTempDir(t, "task-path-bin")
	if strings.Contains(os.Getenv("PATH"), binDir) {
		t.Fatalf("worker PATH unexpectedly contains %v", binDir)
	}
	writeProgram(t, binDir, "gw-task-path-probe", "found in task PATH")
	payload := GenericWorkerPayload{
		Command:    [][]string{{"gw-task-path-probe"}},
		Env:        map[string]string{"PATH": binDir + ":/usr/bin:/bin"},
		MaxRunTime: 30,
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)

	_ = submitAndAssert(t, td, payload, "completed", "completed")

	if logtext := LogText(t); !strings.Contains(logtext, "found in task PATH") {
		t.Fatalf("Expected log to contain program output, but it doesn't:\n%v", logtext)
	}
}

// A lookup that doesn't complete in time is killed, and reported as an error.
func TestLookUpProgramAsTaskUserTimesOut(t *testing.T) {
	if engine != "insecure" {
		t.Skip("needs no task user, so only run on the insecure engine")
	}
	timeout := lookUpProgramTimeout
	lookUpProgramTimeout = time.Nanosecond
	t.Cleanup(func() { lookUpProgramTimeout = timeout })
	_, err := lookUpProgramAsTaskUser("ls", []string{"PATH=/bin"}, t.TempDir(), nil)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected the lookup to time out, got error %v", err)
	}
}
