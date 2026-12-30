package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	const file = `
go-binaries:
  - linux/amd64
  - darwin/arm64
generic-worker:
  multiuser/linux/amd64: {tier: 1, pool: some-pool}
  insecure/linux/arm64: {tier: 2}
`
	for _, tc := range []struct {
		name, data, key string
		want            []string
	}{
		{"list", file, "go-binaries", []string{"linux/amd64", "darwin/arm64"}},
		{"mapping", file, "generic-worker", []string{"multiuser/linux/amd64", "insecure/linux/arm64"}},
		{"unknown key", file, "catalina", nil},
		{"missing", "catalina: [livelog]", "go-binaries", nil},
		{"empty", "go-binaries: []", "go-binaries", nil},
		{"not a list", "go-binaries: linux/amd64", "go-binaries", nil},
		{"bad platform", "go-binaries: [linux]", "go-binaries", nil},
		{"shell metacharacters", "go-binaries: ['linux/amd64;ls']", "go-binaries", nil},
		{"bad YAML", "go-binaries: [", "go-binaries", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parse([]byte(tc.data), tc.key)
			if tc.want == nil {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

// TestLoad checks the repository's own file, found from a subdirectory.
func TestLoad(t *testing.T) {
	for key := range formats {
		platforms, err := load(key)
		require.NoError(t, err)
		require.NotEmpty(t, platforms)
	}
}
