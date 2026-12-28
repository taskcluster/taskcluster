// Package host provides facilities for interfacing with the host operating
// system, logging activities performed.
package host

import (
	"fmt"
	"io"
	"log"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/host"
	"github.com/taskcluster/shell"
)

// BootTime returns the time the host was booted.
func BootTime() (time.Time, error) {
	bootTime, err := host.BootTime()
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(int64(bootTime), 0), nil
}

// command returns exec.Command(name, arg...), or an error if name is not an
// absolute path. Programs run by this package are always given by absolute
// path, so that which file runs never depends on PATH or the working
// directory.
func command(name string, arg ...string) (*exec.Cmd, error) {
	if !filepath.IsAbs(name) {
		return nil, fmt.Errorf("refusing to run %q: program must be given by absolute path", name)
	}
	return exec.Command(name, arg...), nil
}

// Run is equivalent to exec.Command(name, arg...).Run() but with logging.
// name must be an absolute path.
func Run(name string, arg ...string) (err error) {
	_, err = CombinedOutput(name, arg...)
	return
}

// CombinedOutput is equivalent to exec.Command(name, arg...).CombinedOutput()
// but with logging. name must be an absolute path.
func CombinedOutput(name string, arg ...string) (combinedOutput string, err error) {
	cmd, err := command(name, arg...)
	if err != nil {
		return "", err
	}
	return runCommand(cmd)
}

// Output is like CombinedOutput but only returns Standard Out output. If an
// error is encountered, both standard error and standard output are logged.
// name must be an absolute path.
func Output(name string, arg ...string) (string, error) {
	cmd, err := command(name, arg...)
	if err != nil {
		return "", err
	}

	log.Printf("Running command: %s %s", shell.Escape(name), shell.Escape(arg...))

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", err
	}

	if err := cmd.Start(); err != nil {
		return "", err
	}

	stdoutBytes, err := io.ReadAll(stdout)
	if err != nil {
		return "", err
	}
	stderrBytes, err := io.ReadAll(stderr)
	if err != nil {
		return "", err
	}

	if err := cmd.Wait(); err != nil {
		log.Printf("Error running command: %v", err)
		log.Printf("Standard output:\n%s", stdoutBytes)
		log.Printf("Standard error:\n%s", stderrBytes)
		return "", err
	}

	return string(stdoutBytes), nil
}

// RunBatch calls Run for each command in commands, in sequence. If allowFail
// is false it will return if an error is returned from Run. All errors are
// logged regardless of allowFail. The returned error is the result of the last
// Run call.
func RunBatch(allowFail bool, commands ...[]string) (err error) {
	for _, command := range commands {
		err = Run(command[0], command[1:]...)
		if err != nil {
			log.Printf("%v", err)
			if !allowFail {
				return err
			}
		}
	}
	return err
}

// RunIgnoreError calls CombinedOutput(comand, args...). If errString is found
// in the command output, found is true and err is nil.  Otherwise found is
// false, and err is the error returned from CombinedOutput (possibly nil).
func RunIgnoreError(errString string, command string, args ...string) (found bool, err error) {
	output, err := CombinedOutput(command, args...)
	if err != nil {
		if strings.Contains(output, errString) {
			return true, nil
		}
	}
	return false, err
}

// runCommand logs cmd.Args, calls cmd.CombinedOutput(), and if an error
// occurs, logs the command output. It does not log the error, it is expected
// that the caller takes care of logging error, if required. The caller is not
// expected to log the command output in the case of failure, since this
// function has already done that. The combined output is cast to a string and
// returned together with the error.
func runCommand(cmd *exec.Cmd) (combinedOutput string, err error) {
	log.Print("Running command: " + shell.Escape(cmd.Args...))
	out, err := cmd.CombinedOutput()
	if err != nil {
		log.Print("Error running command:")
		log.Print(string(out))
	}
	return string(out), err
}
