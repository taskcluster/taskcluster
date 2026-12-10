package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
)

// lookPathResult is written to stdout by the lookpath target.
type lookPathResult struct {
	// Path is the path returned by exec.LookPath, if any. It is a []byte,
	// which encoding/json encodes as base64, so that paths that are not
	// valid UTF-8 are preserved.
	Path []byte `json:"path"`
	// Error is empty if the program was found, "not-found" for
	// exec.ErrNotFound, "dot" for exec.ErrDot, and otherwise the text of
	// the error returned by exec.LookPath.
	Error string `json:"error,omitempty"`
}

// lookPath reads a program name from in, looks it up with exec.LookPath
// using this process's PATH, and writes a JSON-encoded lookPathResult to
// out. It is run as the task user, with only the task's PATH in its
// environment, by lookUpProgramAsTaskUser.
//
// This is not a fork of the standard library's lookup: it calls
// exec.LookPath unchanged. exec.LookPath always searches the calling
// process's own PATH (os.Getenv("PATH"), see
// https://github.com/golang/go/blob/go1.27.5/src/os/exec/lp_unix.go), and
// Go has declined to add a variant that takes a PATH
// (https://github.com/golang/go/issues/20081,
// https://github.com/golang/go/issues/60604). Running it in a process
// whose environment holds only the task's PATH gives exactly Go's lookup
// rules and errors, for the task's PATH and the task user.
func lookPath(in io.Reader, out io.Writer) error {
	const maxNameLength = 1 << 16
	name, err := io.ReadAll(io.LimitReader(in, maxNameLength+1))
	if err != nil {
		return fmt.Errorf("could not read program name from stdin: %w", err)
	}
	if len(name) > maxNameLength {
		return fmt.Errorf("program name on stdin is longer than %v bytes", maxNameLength)
	}
	lp, err := exec.LookPath(string(name))
	result := lookPathResult{Path: []byte(lp)}
	switch {
	case err == nil:
	case errors.Is(err, exec.ErrNotFound):
		result.Error = "not-found"
	case errors.Is(err, exec.ErrDot):
		result.Error = "dot"
	default:
		result.Error = err.Error()
	}
	return json.NewEncoder(out).Encode(result)
}
