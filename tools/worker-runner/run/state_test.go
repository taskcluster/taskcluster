package run

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
	taskcluster "github.com/taskcluster/taskcluster/v120/clients/client-go"
	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/trust/trusttest"
)

func makeState() State {
	return State{
		RootURL: "https://tc.example.com",
		Credentials: taskcluster.Credentials{
			ClientID: "cli",
		},
		WorkerPoolID: "wp/id",
		WorkerGroup:  "wg",
		WorkerID:     "wid",
		WorkerLocation: map[string]string{
			"cloud": "mushroom",
		},
	}
}

func TestCheckProviderResultsNoRootURL(t *testing.T) {
	state := makeState()
	state.RootURL = ""
	require.Error(t, state.CheckProviderResults())
}

func TestCheckProviderResultsRootURLwithSlash(t *testing.T) {
	state := makeState()
	state.RootURL = "https://tc.example.com/"
	require.Error(t, state.CheckProviderResults())
}

func TestCheckProviderResultsNoClientID(t *testing.T) {
	state := makeState()
	state.Credentials.ClientID = ""
	require.Error(t, state.CheckProviderResults())
}

func TestCheckProviderResultsNoWorkerPoolID(t *testing.T) {
	state := makeState()
	state.WorkerPoolID = ""
	require.Error(t, state.CheckProviderResults())
}

func TestCheckProviderResultsNoWorkerGroup(t *testing.T) {
	state := makeState()
	state.WorkerGroup = ""
	require.Error(t, state.CheckProviderResults())
}

func TestCheckProviderResultsNoWorkerID(t *testing.T) {
	state := makeState()
	state.WorkerID = ""
	require.Error(t, state.CheckProviderResults())
}

func TestCheckProviderResultsNoCloud(t *testing.T) {
	state := makeState()
	delete(state.WorkerLocation, "cloud")
	require.Error(t, state.CheckProviderResults())
}

func TestReadCacheFile(t *testing.T) {
	dir := t.TempDir()
	cachePath := filepath.Join(dir, "cache.json")

	t.Run("NotFound", func(t *testing.T) {
		var state State
		found, err := ReadCacheFile(&state, cachePath)
		require.NoError(t, err)
		require.False(t, found)
	})

	t.Run("Found", func(t *testing.T) {
		var state State

		var cachedState = &State{
			RootURL: "foo",
		}
		err := cachedState.WriteCacheFile(cachePath)
		require.NoError(t, err)

		found, err := ReadCacheFile(&state, cachePath)

		require.NoError(t, err)
		require.True(t, found)
		require.Equal(t, "foo", state.RootURL)
	})

	// The perms package checks handling of perms across platforms; here we
	// only need to check that ReadCacheFile correctly handles the error from
	// that package, and it is easiest to trigger that on linux.
	if runtime.GOOS == "linux" {
		t.Run("BadPerms", func(t *testing.T) {
			var state State
			cachePath := filepath.Join(dir, "cache-badperms.json")

			err := os.WriteFile(cachePath, []byte(`{"RootURL":"foo"}`), 0644)
			require.NoError(t, err)

			found, err := ReadCacheFile(&state, cachePath)

			require.Error(t, err)
			require.True(t, found)
			require.NotEqual(t, "foo", state.RootURL)
		})
	}
}

func TestReadCacheFileRefusesDirOthersCanChange(t *testing.T) {
	dir := filepath.Join(trusttest.Dir(t), "cache")
	require.NoError(t, os.Mkdir(dir, 0o700))
	trusttest.Restrict(t, dir)
	cachePath := filepath.Join(dir, "cache.json")
	require.NoError(t, (&State{RootURL: "foo"}).WriteCacheFile(cachePath))

	var state State
	found, err := ReadCacheFile(&state, cachePath)
	require.NoError(t, err)
	require.True(t, found)

	trusttest.LetOthersWrite(t, dir)
	state = State{}
	_, err = ReadCacheFile(&state, cachePath)
	require.ErrorContains(t, err, dir)
	require.Empty(t, state.RootURL)

	// a missing cache file is only an error if its directory isn't protected
	require.NoError(t, os.Remove(cachePath))
	_, err = ReadCacheFile(&state, cachePath)
	require.ErrorContains(t, err, dir)
}

// With the trust checks on, a cache file that passes them is read even if
// its ACL isn't the exact owner-only one perms.WritePrivateFile sets (e.g.
// after an operator reset the directory's ACLs to inherit SYSTEM and
// Administrators only).
func TestReadCacheFileTrustedPermissions(t *testing.T) {
	dir := trusttest.Dir(t)
	cachePath := filepath.Join(dir, "cache.json")
	require.NoError(t, os.WriteFile(cachePath, []byte(`{"RootURL":"foo"}`), 0o600))
	trusttest.Restrict(t, cachePath)

	var state State
	found, err := ReadCacheFile(&state, cachePath)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "foo", state.RootURL)
}
