package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLocate(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, b := filepath.Join(root, "tools", "a"), filepath.Join(root, "tools", "b")
	for _, dir := range []string{a, b} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := locate(a, ""); err == nil {
		t.Error("expected an error without " + productsFile)
	}
	if err := os.WriteFile(filepath.Join(root, productsFile), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct{ cwd, initCwd, dir string }{
		"pnpm script run from the root":         {root, root, root},
		"pnpm script run from a subdirectory":   {root, a, a},
		"pnpm -C, run from outside the repo":    {root, outside, root},
		"without pnpm":                          {a, "", a},
		"build.sh, itself run by a pnpm script": {a, b, a},
	} {
		t.Run(name, func(t *testing.T) {
			gotRoot, gotDir, err := locate(tc.cwd, tc.initCwd)
			if err != nil {
				t.Fatal(err)
			}
			if gotRoot != root || gotDir != tc.dir {
				t.Errorf("got root %s and directory %s, expected %s and %s", gotRoot, gotDir, root, tc.dir)
			}
		})
	}
}

func TestProducts(t *testing.T) {
	root := t.TempDir()
	content := `
tools/b: {binary: b, platforms: go-binaries}
tools/a: {binary: a, platforms: go-binaries}
toolsets/c: {binary: c, platforms: go-binaries}
`
	if err := os.WriteFile(filepath.Join(root, productsFile), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	for dir, expected := range map[string][]string{
		".":       {"tools/a", "tools/b", "toolsets/c"},
		"tools":   {"tools/a", "tools/b"},
		"tools/a": {"tools/a"},
		"tool":    nil,
		"ui":      nil,
	} {
		products, err := runner{root: root, dir: dir}.products()
		if (err != nil) != (expected == nil) {
			t.Errorf("%s: unexpected error value: %v", dir, err)
		}
		var dirs []string
		for _, p := range products {
			dirs = append(dirs, p.dir)
		}
		if !reflect.DeepEqual(dirs, expected) {
			t.Errorf("%s: got %v, expected %v", dir, dirs, expected)
		}
	}
	if _, err := parseProducts([]byte("tools/a: {binary: a}")); err == nil {
		t.Error("expected an error for a product without platforms")
	}
}

func TestRunAllCarriesOnAfterFailure(t *testing.T) {
	ran := []string{}
	step := func(name string, err error) script {
		return script{name, func() error {
			ran = append(ran, name)
			return err
		}}
	}
	err := runAll([]script{step("lint", errors.New("oops")), step("build", nil), step("test", nil)})
	if err == nil || err.Error() != "failed: lint" {
		t.Errorf("unexpected error value: %v", err)
	}
	if !reflect.DeepEqual(ran, []string{"lint", "build", "test"}) {
		t.Errorf("only ran %v", ran)
	}
	if err := runAll([]script{step("lint", nil)}); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestHostOnlyPlatforms(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, _, err := locate(cwd, "")
	if err != nil {
		t.Fatal(err)
	}
	p := product{dir: "tools/a", Platforms: "go-binaries"}
	all, err := runner{root: root}.productPlatforms(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 2 {
		t.Errorf("expected several platforms, got %v", all)
	}
	host, err := runner{root: root, hostOnly: true}.productPlatforms(p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(host, []string{hostPlatform()}) {
		t.Errorf("expected only %s, got %v", hostPlatform(), host)
	}
}
