package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const productsFile = ".products.yml"

type product struct {
	dir       string
	Binary    string `yaml:"binary"`
	Platforms string `yaml:"platforms"`
}

// products returns the products in the directory, sorted by directory.
func (r runner) products() ([]product, error) {
	data, err := os.ReadFile(filepath.Join(r.root, productsFile))
	if err != nil {
		return nil, err
	}
	all, err := parseProducts(data)
	if err != nil {
		return nil, err
	}
	products := slices.DeleteFunc(slices.Clone(all), func(p product) bool {
		return r.dir != "." && p.dir != r.dir && !strings.HasPrefix(p.dir, r.dir+"/")
	})
	if len(products) == 0 {
		dirs := []string{}
		for _, p := range all {
			dirs = append(dirs, p.dir)
		}
		return nil, fmt.Errorf("%s isn't in %s yet; it has: %s", r.dir, productsFile, strings.Join(dirs, ", "))
	}
	return products, nil
}

func parseProducts(data []byte) ([]product, error) {
	var byDir map[string]product
	if err := yaml.Unmarshal(data, &byDir); err != nil {
		return nil, fmt.Errorf("%s: %w", productsFile, err)
	}
	products := []product{}
	for dir, p := range byDir {
		if p.Binary == "" || p.Platforms == "" {
			return nil, fmt.Errorf("%s: %s needs a binary and platforms", productsFile, dir)
		}
		p.dir = dir
		products = append(products, p)
	}
	slices.SortFunc(products, func(a, b product) int { return strings.Compare(a.dir, b.dir) })
	return products, nil
}

// productPlatforms returns the platforms to build the product for.
func (r runner) productPlatforms(p product) ([]string, error) {
	platforms, err := r.platforms(p.Platforms)
	if err != nil || !r.hostOnly {
		return platforms, err
	}
	if !slices.Contains(platforms, hostPlatform()) {
		return nil, fmt.Errorf("%s doesn't support this machine's platform (%s)", p.dir, hostPlatform())
	}
	return []string{hostPlatform()}, nil
}

// platforms returns the platforms under the given key in .platforms.yml.
func (r runner) platforms(key string) ([]string, error) {
	// GOOS and GOARCH might be set in order to build for another platform
	out, err := r.output([]string{"GOOS=", "GOARCH="}, "go", "run", "./internal/platforms", key)
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}
