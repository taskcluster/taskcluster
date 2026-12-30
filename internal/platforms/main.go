// Command platforms prints the platforms that .platforms.yml lists under a
// key, one per line and in the order of the file, for the Go build scripts:
//
//	go run github.com/taskcluster/taskcluster/v120/internal/platforms go-binaries
//
// It looks for .platforms.yml in the current directory and its parents.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

const fileName = ".platforms.yml"

// formats has the format of the platforms under each supported key.
var formats = map[string]*regexp.Regexp{
	"go-binaries":    regexp.MustCompile(`^[a-z0-9]+/[a-z0-9]+$`),
	"generic-worker": regexp.MustCompile(`^[a-z0-9]+/[a-z0-9]+/[a-z0-9]+$`),
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: platforms go-binaries|generic-worker")
		os.Exit(64)
	}
	platforms, err := load(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "platforms:", err)
		os.Exit(1)
	}
	fmt.Println(strings.Join(platforms, "\n"))
}

func load(key string) ([]string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	for {
		data, err := os.ReadFile(filepath.Join(dir, fileName))
		if err == nil {
			return parse(data, key)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, fmt.Errorf("no %s in the current directory or its parents", fileName)
		}
		dir = parent
	}
}

// parse returns the platforms under key, which is either a list of platforms
// or a mapping with platforms as its keys.
func parse(data []byte, key string) ([]string, error) {
	format, ok := formats[key]
	if !ok {
		return nil, fmt.Errorf("unknown key %q", key)
	}
	var doc map[string]yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", fileName, err)
	}
	node := doc[key]
	step := 1
	switch node.Kind {
	case yaml.SequenceNode:
	case yaml.MappingNode:
		step = 2 // Content alternates between keys and values
	default:
		return nil, fmt.Errorf("%s: %s must be a list or mapping of platforms", fileName, key)
	}
	platforms := []string{}
	for i := 0; i < len(node.Content); i += step {
		platform := node.Content[i].Value
		if !format.MatchString(platform) {
			return nil, fmt.Errorf("%s: %s: %q is not a valid platform", fileName, key, platform)
		}
		platforms = append(platforms, platform)
	}
	if len(platforms) == 0 {
		return nil, fmt.Errorf("%s: %s must not be empty", fileName, key)
	}
	return platforms, nil
}
