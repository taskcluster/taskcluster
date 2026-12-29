// Command goscripts implements the Go scripts in the root package.json:
//
//	pnpm lint:go   lint the Go code
//	pnpm build:go  build the binaries of the products in .products.yml
//	pnpm test:go   vet and test the Go code
//	pnpm all       all of the above, for each product in .products.yml
//
// They act on the directory they are run from, and everything below it. By
// default they cover every supported platform as far as this machine can: tests
// only run for this machine's platform, but are type-checked for the others.
// With --host-only they only cover this machine's platform.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// engineTag is a build tag that generic-worker needs, and other code ignores.
const engineTag = "multiuser"

type runner struct {
	root     string // of the repository
	dir      string // to act on, relative to root, with forward slashes
	hostOnly bool
	out      string // directory for binaries; the product's own if empty
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: goscripts lint|build|test|all [--host-only] [--out <dir>]")
	}
	verb := args[0]
	r := runner{}
	flags := flag.NewFlagSet(verb, flag.ContinueOnError)
	flags.BoolVar(&r.hostOnly, "host-only", false, "only cover this machine's platform")
	if verb == "build" {
		flags.StringVar(&r.out, "out", "", "`directory` to build into (default: the product's directory)")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	var caller string
	r.root, caller, err = locate(cwd, os.Getenv("INIT_CWD"))
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(r.root, caller)
	if err != nil {
		return err
	}
	r.dir = filepath.ToSlash(rel)
	if r.out != "" && !filepath.IsAbs(r.out) {
		r.out = filepath.Join(caller, r.out)
	}
	switch verb {
	case "lint":
		return r.lint()
	case "build":
		return r.build()
	case "test":
		return r.test()
	case "all":
		return r.all()
	}
	return fmt.Errorf("unknown command %q", verb)
}

// locate returns the root of the repository containing cwd, and the directory
// to act on. pnpm runs root scripts in the root, with the directory it was
// called from in INIT_CWD. If cwd isn't the root, then pnpm didn't start us
// directly, and INIT_CWD may be left over from another script.
func locate(cwd, initCwd string) (root, dir string, err error) {
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return "", "", err
	}
	root = cwd
	for {
		if _, err := os.Stat(filepath.Join(root, productsFile)); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			return "", "", fmt.Errorf("no %s in %s or its parents", productsFile, cwd)
		}
		root = parent
	}
	if root != cwd || initCwd == "" {
		return root, cwd, nil
	}
	dir, err = filepath.EvalSymlinks(initCwd)
	if err != nil {
		return "", "", err
	}
	if !within(root, dir) {
		return root, root, nil
	}
	return root, dir, nil
}

func within(parent, dir string) bool {
	rel, err := filepath.Rel(parent, dir)
	return err == nil && filepath.IsLocal(rel)
}

// packages is the Go package pattern for everything in the directory.
func (r runner) packages() string {
	if r.dir == "." {
		return "./..."
	}
	return "./" + r.dir + "/..."
}

// hasPackages returns whether the directory has any packages for the given
// GOOS (as an environment variable) and build tag.
func (r runner) hasPackages(goos, tag string) (bool, error) {
	out, err := r.output([]string{goos, "CGO_ENABLED=0"}, "go", "list", "-tags", tag, r.packages())
	return strings.TrimSpace(out) != "", err
}

func (r runner) goFiles() ([]string, error) {
	out, err := r.output(nil, "git", "ls-files", "-z", "--", r.dir)
	if err != nil {
		return nil, err
	}
	files := slices.DeleteFunc(strings.Split(out, "\x00"), func(f string) bool {
		return !strings.HasSuffix(f, ".go")
	})
	if len(files) == 0 {
		return nil, fmt.Errorf("no Go files in %s", r.dir)
	}
	return files, nil
}

func (r runner) lint() error {
	files, err := r.goFiles()
	if err != nil {
		return err
	}
	step("goimports")
	// goimports also applies gofmt formatting, so this covers gofmt too.
	// In batches, as command lines have a limited length.
	var unformatted strings.Builder
	for batch := range slices.Chunk(files, 200) {
		out, err := r.output(nil, "go", append([]string{"tool", "goimports", "-l"}, batch...)...)
		if err != nil {
			return err
		}
		unformatted.WriteString(out)
	}
	if unformatted.Len() > 0 {
		return fmt.Errorf("go files not formatted with goimports (fix with `go tool goimports -w <file>`):\n%s", unformatted.String())
	}

	step("go mod tidy -diff")
	if err := r.command(nil, "go", "mod", "tidy", "-diff"); err != nil {
		return fmt.Errorf("go.mod/go.sum are not tidy (fix with `go mod tidy`): %w", err)
	}

	// golangci-lint checks one GOOS at a time, so lint each OS and engine that
	// generic-worker supports; the other Go code is covered along the way. No
	// package uses cgo, so linting another OS from this host checks the same
	// code as linting on it.
	platforms, err := r.platforms("generic-worker")
	if err != nil {
		return err
	}
	targets := []string{}
	for _, platform := range platforms {
		target := platform[:strings.LastIndex(platform, "/")]
		if r.hostOnly && !strings.HasSuffix(target, "/"+runtime.GOOS) {
			continue
		}
		targets = append(targets, target)
	}
	slices.Sort(targets)
	for _, target := range slices.Compact(targets) {
		engine, goos, _ := strings.Cut(target, "/")
		if ok, err := r.hasPackages("GOOS="+goos, engine); err != nil {
			return err
		} else if !ok {
			fmt.Printf("Nothing to lint for %s (%s engine)\n", goos, engine)
			continue
		}
		step("golangci-lint for " + goos + " (" + engine + " engine)")
		if err := r.command([]string{"GOOS=" + goos}, "golangci-lint", "run", "--allow-serial-runners", "--build-tags", engine, "--timeout=5m", r.packages()); err != nil {
			return err
		}
	}
	return nil
}

func (r runner) build() error {
	products, err := r.products()
	if err != nil {
		return err
	}
	revision, err := r.output(nil, "git", "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	revision = strings.TrimSpace(revision)
	for _, p := range products {
		platforms, err := r.productPlatforms(p)
		if err != nil {
			return err
		}
		out := r.out
		if out == "" {
			out = filepath.Join(r.root, filepath.FromSlash(p.dir))
		}
		for _, platform := range platforms {
			goos, goarch, _ := strings.Cut(platform, "/")
			binary := filepath.Join(out, p.Binary+"-"+goos+"-"+goarch)
			step("build " + filepath.Base(binary))
			if err := r.command(
				[]string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=0"},
				"go", "build", "-ldflags", "-X main.revision="+revision, "-o", binary, "./"+p.dir,
			); err != nil {
				return err
			}
			// Windows only runs files with an executable extension
			if platform != hostPlatform() || runtime.GOOS == "windows" {
				continue
			}
			version, err := r.output(nil, binary, "--version")
			if err != nil {
				return err
			}
			if !strings.Contains(version, revision) {
				return fmt.Errorf("%s --version doesn't show revision %s: %s", binary, revision, version)
			}
		}
	}
	return nil
}

func (r runner) test() error {
	if _, err := r.goFiles(); err != nil {
		return err
	}
	platforms := []string{hostPlatform()}
	if !r.hostOnly {
		others, err := r.platforms("go-binaries")
		if err != nil {
			return err
		}
		for _, platform := range others {
			if platform != hostPlatform() {
				platforms = append(platforms, platform)
			}
		}
	}
	// vet type-checks the tests too, so this finds tests that don't compile
	for _, platform := range platforms {
		goos, goarch, _ := strings.Cut(platform, "/")
		if ok, err := r.hasPackages("GOOS="+goos, engineTag); err != nil {
			return err
		} else if !ok {
			fmt.Printf("Nothing to vet for %s\n", platform)
			continue
		}
		step("go vet for " + platform)
		if err := r.command([]string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=0"}, "go", "vet", "-tags", engineTag, r.packages()); err != nil {
			return err
		}
	}
	args := []string{"test", "-tags", engineTag}
	env := []string{"CGO_ENABLED=0"}
	if r.canRace() {
		// -vet=off: see https://github.com/golang/go/issues/27089#issuecomment-415329050
		args = append(args, "-race", "-vet=off")
		env = []string{"CGO_ENABLED=1", "GORACE=history_size=7"}
	} else {
		fmt.Println("Not using the race detector: it needs a C compiler and a supported platform")
	}
	step("go test for " + hostPlatform())
	return r.command(env, "go", append(args, "-v", r.packages())...)
}

// canRace returns whether the race detector works here, see
// https://go.dev/doc/articles/race_detector#Requirements
func (r runner) canRace() bool {
	if !slices.Contains([]string{"darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64", "windows/amd64"}, hostPlatform()) {
		return false
	}
	cc, err := r.output(nil, "go", "env", "CC")
	if err != nil {
		return false
	}
	name, _, _ := strings.Cut(strings.TrimSpace(cc), " ")
	_, err = exec.LookPath(name)
	return err == nil
}

// all runs every script for each product.
func (r runner) all() error {
	products, err := r.products()
	if err != nil {
		return err
	}
	scripts := []script{}
	for _, p := range products {
		pr := r
		pr.dir = p.dir
		scripts = append(scripts,
			script{p.dir + " lint:go", pr.lint},
			script{p.dir + " build:go", pr.build},
			script{p.dir + " test:go", pr.test},
		)
	}
	return runAll(scripts)
}

type script struct {
	name string
	run  func() error
}

// runAll runs the scripts, carrying on after failures so that one run shows
// everything there is to fix.
func runAll(scripts []script) error {
	results := []string{}
	failed := []string{}
	for _, s := range scripts {
		result := "passed"
		if err := s.run(); err != nil {
			fmt.Fprintln(os.Stderr, "ERROR:", err)
			result = "FAILED"
			failed = append(failed, s.name)
		}
		results = append(results, result+"  "+s.name)
	}
	fmt.Printf("\n%s\n", strings.Join(results, "\n"))
	if len(failed) > 0 {
		return fmt.Errorf("failed: %s", strings.Join(failed, ", "))
	}
	return nil
}

func hostPlatform() string {
	return runtime.GOOS + "/" + runtime.GOARCH
}

func step(name string) {
	fmt.Printf("==> %s\n", name)
}

func (r runner) prepare(env []string, name string, args []string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Dir = r.root
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = os.Stderr
	return cmd
}

func (r runner) command(env []string, name string, args ...string) error {
	cmd := r.prepare(env, name, args)
	cmd.Stdout = os.Stdout
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func (r runner) output(env []string, name string, args ...string) (string, error) {
	out, err := r.prepare(env, name, args).Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return string(out), nil
}
