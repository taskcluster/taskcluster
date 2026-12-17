//go:build multiuser

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// dockerImageRepo is the repository of the Linux image that multiuser tests
// run in when there is no native setup. The tag is a hash of Dockerfile.test,
// so a changed Dockerfile always gets a fresh image.
const dockerImageRepo = "gw-test-multiuser"

// innerTestBinary is where the test binary is compiled inside the container.
const innerTestBinary = "/tmp/generic-worker.test"

// dockerContainerLabel marks the containers Docker mode starts with the
// checkout they mount, so that ones left running by a killed test run can be
// removed by the next run on that checkout, without touching the containers
// of concurrent runs on other checkouts (e.g. other tasks on the same worker).
const dockerContainerLabel = "gw-test-multiuser.checkout"

// dockerPIDLabel records the pid of the host test binary that started a
// container, so cleanup can tell leftovers from runs still in progress.
const dockerPIDLabel = "gw-test-multiuser.pid"

func TestMain(m *testing.M) {
	// Already inside Docker — run tests normally
	if os.Getenv("GW_IN_DOCKER") == "1" {
		os.Exit(m.Run())
	}

	// next-task-user.json exists — can run natively (CI or production setup),
	// unless Docker mode was asked for explicitly (a stale next-task-user.json
	// must not silently switch `pnpm test:generic-worker:docker` to native mode)
	if os.Getenv("GW_TESTS_DOCKER") != "1" {
		if _, err := os.Stat(filepath.Join(cwd, "next-task-user.json")); err == nil {
			os.Exit(m.Run())
		}
	}

	// No native setup — route to Docker if available
	if !dockerAvailable() {
		fmt.Fprintln(os.Stderr, "Multiuser tests require either Docker or a pre-configured next-task-user.json.")
		fmt.Fprintln(os.Stderr, "These tests create OS user accounts and are not meant to run directly on your machine.")
		fmt.Fprintln(os.Stderr, "Ensure Docker is running before running them locally.")
		os.Exit(1)
	}

	os.Exit(runInDocker())
}

// dockerAvailable checks whether Docker is installed and the daemon is running.
func dockerAvailable() bool {
	return exec.Command("docker", "info").Run() == nil
}

// repoRoot walks up from cwd to find the directory containing go.mod.
func repoRoot() (string, error) {
	dir := cwd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not find go.mod in any parent of %s", cwd)
		}
		dir = parent
	}
}

// ensureDockerImage returns the image for the current Dockerfile.test,
// building it if no image with that content hash exists yet.
func ensureDockerImage() (string, error) {
	dockerfile, err := os.ReadFile(filepath.Join(cwd, "Dockerfile.test"))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(dockerfile)
	image := dockerImageRepo + ":" + hex.EncodeToString(sum[:])[:16]

	if exec.Command("docker", "image", "inspect", image).Run() == nil {
		return image, nil
	}

	fmt.Fprintf(os.Stderr, "Building Docker image %s...\n", image)
	// The Dockerfile copies nothing in, so build without a context.
	build := exec.Command("docker", "build", "--quiet", "-t", image, "-")
	build.Stdin = bytes.NewReader(dockerfile)
	out, err := build.CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s", out)
		return "", err
	}
	return image, nil
}

// removeLeftoverContainers removes Docker-mode containers on this checkout
// whose test run has gone (killing the host test binary doesn't stop its
// container). Containers of runs still in progress, e.g. another `go test` on
// the same checkout, are left alone.
func removeLeftoverContainers(checkout string) {
	out, err := exec.Command("docker", "ps", "-a",
		"--filter", "label="+dockerContainerLabel+"="+checkout,
		"--format", `{{.ID}} {{.Label "`+dockerPIDLabel+`"}}`).Output()
	if err != nil {
		return
	}
	var ids []string
	for line := range strings.Lines(string(out)) {
		id, pid, _ := strings.Cut(strings.TrimSpace(line), " ")
		if n, err := strconv.Atoi(pid); err == nil && processAlive(n) {
			continue
		}
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	fmt.Fprintf(os.Stderr, "Removing %d leftover Docker-mode container(s)...\n", len(ids))
	_ = exec.Command("docker", append([]string{"rm", "-f"}, ids...)...).Run()
}

// processAlive reports whether a process with this pid is running.
func processAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		// FindProcess fails on Windows if the process doesn't exist
		return true
	}
	return p.Signal(syscall.Signal(0)) == nil
}

// innerBuildFlags returns the go test build flags for compiling the test
// binary in the container: the -tags, -race, -ldflags and -gcflags this test
// binary was built with. If it was built without -ldflags, the revision is
// set from the host's git checkout, as TestRevisionNumberStored needs it.
func innerBuildFlags() ([]string, error) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil, errors.New("test binary has no build info")
	}
	settings := map[string]string{}
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	// The host already vetted the package; see golang/go#27089 for -race.
	flags := []string{"-vet=off", "-tags=" + settings["-tags"]}
	if settings["-race"] == "true" {
		flags = append(flags, "-race")
	}
	if v := settings["-gcflags"]; v != "" {
		flags = append(flags, "-gcflags="+v)
	}
	ldflags := settings["-ldflags"]
	if ldflags == "" {
		rev, err := exec.Command("git", "rev-parse", "HEAD").Output()
		if err != nil {
			return nil, fmt.Errorf("getting git revision: %w", err)
		}
		modPath, err := exec.Command("go", "list", "-m").Output()
		if err != nil {
			return nil, fmt.Errorf("getting module path: %w", err)
		}
		ldflags = fmt.Sprintf("-X %s/workers/generic-worker.revision=%s", strings.TrimSpace(string(modPath)), strings.TrimSpace(string(rev)))
	}
	return append(flags, "-ldflags="+ldflags), nil
}

// innerTestArgs returns the -test.* arguments this binary was given, to pass
// unchanged to the test binary in the container. Flags naming host paths
// can't work there, so they are dropped.
func innerTestArgs() []string {
	var args []string
	for _, arg := range os.Args[1:] {
		name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		switch name {
		case "test.testlogfile":
			// set by go test for result caching; not useful in the container
		case "test.gocoverdir", "test.outputdir", "test.coverprofile", "test.cpuprofile",
			"test.memprofile", "test.blockprofile", "test.mutexprofile", "test.trace", "test.fuzzcachedir":
			fmt.Fprintf(os.Stderr, "Ignoring %s: not supported in Docker mode\n", arg)
		default:
			args = append(args, arg)
		}
	}
	return args
}

// innerScript builds the helper binaries the tests need, compiles the test
// binary with the build flags before "--", and runs it with the arguments
// after "--". Arguments are passed as positional parameters, never
// interpolated into the script.
const innerScript = `set -eu
build=()
while [ "$1" != -- ]; do build+=("$1"); shift; done
shift
go install ../../tools/livelog ../../tools/taskcluster-proxy
go install -tags multiuser ./...
go test -c -o ` + innerTestBinary + ` "${build[@]}" .
exec ` + innerTestBinary + ` "$@"
`

func runInDocker() int {
	root, err := repoRoot()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error finding repo root: %v\n", err)
		return 1
	}
	// resolve symlinks, so the checkout label is the same however it's reached
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	// The tests run tasks as new OS users inside the container, so they must
	// be able to traverse the mounted checkout. Fail clearly rather than with
	// a "permission denied" from every task.
	if info, err := os.Stat(root); err != nil {
		fmt.Fprintf(os.Stderr, "Error checking repo root: %v\n", err)
		return 1
	} else if info.Mode().Perm()&0o001 == 0 {
		fmt.Fprintf(os.Stderr, "Multiuser tests in Docker need other users to be able to traverse %v (mode %v); run: chmod o+x %v\n", root, info.Mode().Perm(), root)
		return 1
	}

	image, err := ensureDockerImage()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error building Docker image: %v\n", err)
		return 1
	}

	buildFlags, err := innerBuildFlags()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error determining build flags: %v\n", err)
		return 1
	}

	fmt.Fprintf(os.Stderr, "Running multiuser tests in Docker (%s)...\n", image)

	removeLeftoverContainers(root)
	args := []string{
		"run", "--rm", "--init",
		"--label", dockerContainerLabel + "=" + root,
		"--label", dockerPIDLabel + "=" + strconv.Itoa(os.Getpid()),
		"-v", root + ":/src",
		"-v", "gw-test-gomodcache:/go/pkg/mod",
		"-v", "gw-test-gobuildcache:/root/.cache/go-build",
		"-e", "GW_IN_DOCKER=1",
		// Only the checkout is mounted; in a git worktree its .git points
		// outside it. The revision comes from the host via -ldflags instead.
		"-e", "GOFLAGS=-buildvcs=false",
		// passed through from the host only if set there
		"-e", "GORACE",
		"-w", "/src/workers/generic-worker",
		image,
		"bash", "-c", innerScript, "bash",
	}
	args = append(args, buildFlags...)
	args = append(args, "--")
	args = append(args, innerTestArgs()...)

	cmd := exec.Command("docker", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			return exitErr.ExitCode()
		}
		fmt.Fprintf(os.Stderr, "Error running Docker: %v\n", err)
		return 1
	}
	return 0
}
