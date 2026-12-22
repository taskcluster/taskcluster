//go:build multiuser

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/taskcluster/taskcluster/v120/internal/safefs"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/gwconfig"
	gwruntime "github.com/taskcluster/taskcluster/v120/workers/generic-worker/runtime"
)

// workerTree is a worker installation, laid out in a trusted directory, that
// passes checkTrustedPathsIn.
type workerTree struct {
	root       string
	workingDir string
	configFile string
	executable string
	config     *gwconfig.Config
}

func newWorkerTree(t *testing.T) *workerTree {
	t.Helper()
	root := trustedKeysDir(t)
	wt := &workerTree{
		root:       root,
		workingDir: filepath.Join(root, "worker"),
		executable: filepath.Join(root, "bin", "generic-worker"),
	}
	wt.configFile = filepath.Join(wt.workingDir, "generic-worker.config")
	for _, dir := range []string{wt.workingDir, filepath.Join(root, "bin")} {
		if err := mkdirPrivate(dir); err != nil {
			t.Fatal(err)
		}
	}
	livelog := filepath.Join(root, "bin", "livelog")
	proxy := filepath.Join(root, "bin", "taskcluster-proxy")
	initScript := filepath.Join(root, "bin", "task-user-init")
	for _, f := range []string{wt.configFile, wt.executable, livelog, proxy, initScript} {
		if err := writePrivateFile(f, []byte("x"), false); err != nil {
			t.Fatal(err)
		}
	}
	wt.config = &gwconfig.Config{}
	c := wt.config
	// Relative directories are relative to the working directory.
	c.CachesDir = "caches"
	c.DownloadsDir = "downloads"
	c.ReservedArtifactsDir = filepath.Join(wt.workingDir, "reservedArtifacts")
	c.TasksDir = filepath.Join(root, "tasks")
	c.EnableMounts = true
	c.EnableLiveLog = true
	c.LiveLogExecutable = livelog
	c.EnableTaskclusterProxy = true
	c.TaskclusterProxyExecutable = proxy
	c.RunAfterUserCreation = initScript
	return wt
}

func (wt *workerTree) check() error {
	return checkTrustedPathsIn(wt.config, wt.configFile, wt.workingDir, wt.executable)
}

// wantUntrusted fails unless err reports path as untrusted.
func wantUntrusted(t *testing.T, err error, path string) {
	t.Helper()
	var ue *safefs.UntrustedError
	if !errors.As(err, &ue) {
		t.Fatalf("Expected %v to be reported as untrusted, but got: %v", path, err)
	}
	if !strings.EqualFold(resolved(ue.Path), resolved(path)) {
		t.Fatalf("Expected %v to be reported as untrusted, but got: %v", path, err)
	}
}

// resolved returns path with symlinks resolved, since safefs reports the paths
// it walks (e.g. /private/var on macOS, where /var is a symlink).
func resolved(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	return filepath.Clean(path)
}

func TestTrustedPathsAccepted(t *testing.T) {
	wt := newWorkerTree(t)
	if err := wt.check(); err != nil {
		t.Fatalf("Expected a protected installation to pass, but got: %v", err)
	}
	// Missing directories are created, protected.
	for _, dir := range []string{
		filepath.Join(wt.workingDir, "caches"),
		filepath.Join(wt.workingDir, "downloads"),
		wt.config.ReservedArtifactsDir,
		wt.config.TasksDir,
	} {
		if err := safefs.CheckDir(dir); err != nil {
			t.Errorf("Expected %v to be created protected, but: %v", dir, err)
		}
	}
	// ... and accepted once they exist.
	if err := wt.check(); err != nil {
		t.Fatalf("Expected a protected installation to pass a second time, but got: %v", err)
	}
}

func TestTrustedPathsRejected(t *testing.T) {
	type tc struct {
		name string
		// path returns the path to make writable by others; it is also the
		// path the error must name.
		path func(wt *workerTree) string
	}
	stateFile := func(name string) func(wt *workerTree) string {
		return func(wt *workerTree) string {
			p := filepath.Join(wt.workingDir, name)
			if err := writePrivateFile(p, []byte("{}"), false); err != nil {
				t.Fatal(err)
			}
			return p
		}
	}
	existingDir := func(dir func(wt *workerTree) string) func(wt *workerTree) string {
		return func(wt *workerTree) string {
			d := dir(wt)
			if err := mkdirPrivate(d); err != nil {
				t.Fatal(err)
			}
			return d
		}
	}
	cases := []tc{
		{"config file", func(wt *workerTree) string { return wt.configFile }},
		{"worker executable", func(wt *workerTree) string { return wt.executable }},
		{"directory above the worker executable", func(wt *workerTree) string { return filepath.Dir(wt.executable) }},
		{"livelog executable", func(wt *workerTree) string { return wt.config.LiveLogExecutable }},
		{"taskcluster-proxy executable", func(wt *workerTree) string { return wt.config.TaskclusterProxyExecutable }},
		{"runAfterUserCreation", func(wt *workerTree) string { return wt.config.RunAfterUserCreation }},
		{"working directory", func(wt *workerTree) string { return wt.workingDir }},
		{"tasks directory", existingDir(func(wt *workerTree) string { return wt.config.TasksDir })},
		{"caches directory", existingDir(func(wt *workerTree) string { return filepath.Join(wt.workingDir, "caches") })},
		{"downloads directory", existingDir(func(wt *workerTree) string { return filepath.Join(wt.workingDir, "downloads") })},
		{"reserved artifacts directory", existingDir(func(wt *workerTree) string { return wt.config.ReservedArtifactsDir })},
		{"parent of a missing directory", func(wt *workerTree) string {
			parent := filepath.Join(wt.root, "open")
			if err := mkdirPrivate(parent); err != nil {
				t.Fatal(err)
			}
			wt.config.TasksDir = filepath.Join(parent, "tasks")
			return parent
		}},
	}
	for _, name := range trustedStateFiles {
		cases = append(cases, tc{"state file " + name, stateFile(name)})
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wt := newWorkerTree(t)
			path := c.path(wt)
			makeWritableByOthers(t, path)
			wantUntrusted(t, wt.check(), path)
		})
	}
}

func TestTrustedPathsMissingDirNotCreatedInUntrustedParent(t *testing.T) {
	wt := newWorkerTree(t)
	parent := filepath.Join(wt.root, "open")
	if err := mkdirPrivate(parent); err != nil {
		t.Fatal(err)
	}
	makeWritableByOthers(t, parent)
	wt.config.CachesDir = filepath.Join(parent, "caches")
	wantUntrusted(t, wt.check(), parent)
	if _, err := os.Lstat(wt.config.CachesDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Expected %v not to be created, but stat gave: %v", wt.config.CachesDir, err)
	}
}

func TestTrustedPathsMissingParentsCreated(t *testing.T) {
	wt := newWorkerTree(t)
	wt.config.CachesDir = filepath.Join(wt.root, "a", "b", "caches")
	wt.config.TasksDir = filepath.Join(wt.root, "c", "tasks")
	if err := wt.check(); err != nil {
		t.Fatalf("Expected missing directories to be created, but got: %v", err)
	}
	for _, dir := range []string{
		filepath.Join(wt.root, "a"),
		filepath.Join(wt.root, "a", "b"),
		wt.config.CachesDir,
		filepath.Join(wt.root, "c"),
		wt.config.TasksDir,
	} {
		if err := safefs.CheckDir(dir); err != nil {
			t.Errorf("Expected %v to be created protected, but: %v", dir, err)
		}
	}
}

func TestTrustedPathsConfigReadableByOthers(t *testing.T) {
	wt := newWorkerTree(t)
	makeReadableByOthers(t, wt.configFile)
	wantUntrusted(t, wt.check(), wt.configFile)
}

// The config file is checked before it is read: one that others can change is
// refused as such, although its content is invalid too.
func TestConfigFileCheckedBeforeItIsRead(t *testing.T) {
	configFile := filepath.Join(trustedKeysDir(t), "generic-worker.config")
	run := func() ExitCode {
		t.Helper()
		cmd := exec.Command(gwruntime.GenericWorkerBinary(), "run", "--config", configFile)
		out, err := cmd.CombinedOutput()
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("Expected generic-worker to exit with an error, but got: %v\n%s", err, out)
		}
		return ExitCode(exitErr.ExitCode())
	}
	if got := run(); got != CANT_LOAD_CONFIG {
		t.Fatalf("Missing config file: expected exit code %v, but got %v", CANT_LOAD_CONFIG, got)
	}
	if err := writePrivateFile(configFile, []byte("not json"), false); err != nil {
		t.Fatal(err)
	}
	if got := run(); got != CANT_LOAD_CONFIG {
		t.Fatalf("Protected, invalid config file: expected exit code %v, but got %v", CANT_LOAD_CONFIG, got)
	}
	makeWritableByOthers(t, configFile)
	if got := run(); got != UNTRUSTED_PATH {
		t.Fatalf("Unprotected, invalid config file: expected exit code %v, but got %v", UNTRUSTED_PATH, got)
	}
}

func TestTrustedPathsDisabledFeatureExecutablesNotChecked(t *testing.T) {
	wt := newWorkerTree(t)
	makeWritableByOthers(t, wt.config.LiveLogExecutable)
	makeWritableByOthers(t, wt.config.TaskclusterProxyExecutable)
	wt.config.EnableLiveLog = false
	wt.config.EnableTaskclusterProxy = false
	if err := wt.check(); err != nil {
		t.Fatalf("Expected executables of disabled features to be ignored, but got: %v", err)
	}
}

func TestTrustedPathsMountsDisabled(t *testing.T) {
	wt := newWorkerTree(t)
	caches := filepath.Join(wt.workingDir, "caches")
	if err := mkdirPrivate(caches); err != nil {
		t.Fatal(err)
	}
	makeWritableByOthers(t, caches)
	wt.config.EnableMounts = false
	if err := wt.check(); err != nil {
		t.Fatalf("Expected cachesDir to be ignored when mounts are disabled, but got: %v", err)
	}
	downloads := filepath.Join(wt.workingDir, "downloads")
	if _, err := os.Lstat(downloads); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Expected %v not to be created when mounts are disabled, but stat gave: %v", downloads, err)
	}
}

func TestTrustedPathsSymlinkedExecutable(t *testing.T) {
	wt := newWorkerTree(t)
	// A link in a trusted directory to a trusted file is fine.
	link := filepath.Join(wt.root, "bin", "livelog-link")
	if err := os.Symlink(wt.config.LiveLogExecutable, link); err != nil {
		t.Skipf("Can't create symlinks here: %v", err)
	}
	wt.config.LiveLogExecutable = link
	if err := wt.check(); err != nil {
		t.Fatalf("Expected a symlink in a protected directory to pass, but got: %v", err)
	}
	// A link in a directory others can change is not, even if its target is.
	open := filepath.Join(wt.root, "open")
	if err := mkdirPrivate(open); err != nil {
		t.Fatal(err)
	}
	openLink := filepath.Join(open, "livelog")
	if err := os.Symlink(link, openLink); err != nil {
		t.Fatal(err)
	}
	makeWritableByOthers(t, open)
	wt.config.LiveLogExecutable = openLink
	wantUntrusted(t, wt.check(), open)
}

// A relative symlink target is resolved from the real directory holding the
// link, as the kernel resolves it, not from the path the link was reached by.
func TestTrustedPathsSymlinkRelativeToRealDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("safefs refuses directory links and junctions on Windows")
	}
	wt := newWorkerTree(t)
	realBin := filepath.Join(wt.root, "real", "bin")
	realLib := filepath.Join(wt.root, "real", "lib")
	for _, d := range []string{realBin, realLib} {
		if err := mkdirPrivate(d); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(realLib, "livelog")
	if err := writePrivateFile(target, []byte("x"), false); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "lib", "livelog"), filepath.Join(realBin, "livelog")); err != nil {
		t.Skipf("Can't create symlinks here: %v", err)
	}
	binLink := filepath.Join(wt.root, "gwbin")
	if err := os.Symlink(realBin, binLink); err != nil {
		t.Fatal(err)
	}
	wt.config.LiveLogExecutable = filepath.Join(binLink, "livelog")
	if err := wt.check(); err != nil {
		t.Fatalf("Expected the link's real target to be checked and pass, but got: %v", err)
	}
	makeWritableByOthers(t, target)
	wantUntrusted(t, wt.check(), target)
}

func TestValidateEngineConfigExecutables(t *testing.T) {
	saved := config
	t.Cleanup(func() { config = saved })
	abs := filepath.Join(cwd, "livelog")
	cases := []struct {
		name  string
		setup func(c *gwconfig.Config)
		ok    bool
	}{
		{"absolute paths", func(c *gwconfig.Config) {}, true},
		{"livelog missing", func(c *gwconfig.Config) { c.LiveLogExecutable = "" }, false},
		{"livelog bare name", func(c *gwconfig.Config) { c.LiveLogExecutable = "livelog" }, false},
		{"livelog relative", func(c *gwconfig.Config) { c.LiveLogExecutable = filepath.Join("bin", "livelog") }, false},
		{"livelog missing but disabled", func(c *gwconfig.Config) { c.LiveLogExecutable = ""; c.EnableLiveLog = false }, true},
		{"proxy missing", func(c *gwconfig.Config) { c.TaskclusterProxyExecutable = "" }, false},
		{"proxy bare name", func(c *gwconfig.Config) { c.TaskclusterProxyExecutable = "taskcluster-proxy" }, false},
		{"proxy missing but disabled", func(c *gwconfig.Config) { c.TaskclusterProxyExecutable = ""; c.EnableTaskclusterProxy = false }, true},
		{"runAfterUserCreation unset", func(c *gwconfig.Config) { c.RunAfterUserCreation = "" }, true},
		{"runAfterUserCreation bare name", func(c *gwconfig.Config) { c.RunAfterUserCreation = "init.cmd" }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config = &gwconfig.Config{}
			config.Capacity = 1
			config.EnableLiveLog = true
			config.LiveLogExecutable = abs
			config.EnableTaskclusterProxy = true
			config.TaskclusterProxyExecutable = abs
			config.RunAfterUserCreation = abs
			tc.setup(config)
			err := validateEngineConfig()
			if tc.ok && err != nil {
				t.Fatalf("Expected config to be valid, but got: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("Expected config to be invalid")
			}
		})
	}
}
