package genericworker

import (
	"fmt"
	"strings"
)

// programFromCommandLine returns the program a Windows service command line
// (its BinaryPathName, with environment variables already expanded) runs. A
// quoted program is taken as is. An unquoted one may contain spaces, so, as
// the Service Control Manager does, each space or tab is tried in turn, and the
// first prefix that exists is the program. As when Windows starts it, a
// program without an extension gets ".exe".
func programFromCommandLine(cmdline string, exists func(string) bool) (string, error) {
	cmdline = strings.TrimSpace(cmdline)
	if rest, ok := strings.CutPrefix(cmdline, `"`); ok {
		program, _, ok := strings.Cut(rest, `"`)
		if !ok || program == "" {
			return "", fmt.Errorf("could not find the program in service command line %q", cmdline)
		}
		return withExe(program), nil
	}
	for i := 0; i <= len(cmdline); i++ {
		if i < len(cmdline) && cmdline[i] != ' ' && cmdline[i] != '\t' {
			continue
		}
		prefix := cmdline[:i]
		if prefix == "" {
			continue
		}
		if candidate := withExe(prefix); exists(candidate) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("could not find the program in service command line %q", cmdline)
}

// withExe adds ".exe" to a Windows program path without an extension.
func withExe(program string) string {
	base := program[strings.LastIndexAny(program, `\/`)+1:]
	if strings.Contains(base, ".") {
		return program
	}
	return program + ".exe"
}
