package main

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/gwconfig"
)

// fakeFeature is a Feature that records calls to Initialise and
// ReclaimDiskSpace in calls.
type fakeFeature struct {
	name       string
	enabled    bool
	calls      *[]string
	reclaimErr error
}

func (f *fakeFeature) Name() string                             { return f.name }
func (f *fakeFeature) IsEnabled() bool                          { return f.enabled }
func (f *fakeFeature) IsRequested(task *TaskRun) bool           { return false }
func (f *fakeFeature) NewTaskFeature(task *TaskRun) TaskFeature { return nil }

func (f *fakeFeature) Initialise() error {
	*f.calls = append(*f.calls, "Initialise "+f.name)
	return nil
}

func (f *fakeFeature) RemoveUnusedContent() {
	*f.calls = append(*f.calls, "RemoveUnusedContent "+f.name)
}

func (f *fakeFeature) ReclaimDiskSpace(tasksRunning bool) error {
	*f.calls = append(*f.calls, "ReclaimDiskSpace "+f.name)
	return f.reclaimErr
}

// fakeFeatures returns enabled features a and c, disabled feature b, and an
// enabled feature that doesn't implement DiskSpaceReclaimer.
func fakeFeatures(calls *[]string) []Feature {
	return []Feature{
		&fakeFeature{name: "a", enabled: true, calls: calls},
		&fakeFeature{name: "b", enabled: false, calls: calls},
		&fakeFeature{name: "c", enabled: true, calls: calls},
		&notAReclaimer{fakeFeature{name: "d", enabled: true, calls: calls}},
	}
}

// notAReclaimer is a fakeFeature that doesn't implement DiskSpaceReclaimer.
type notAReclaimer struct {
	f fakeFeature
}

func (n *notAReclaimer) Name() string                             { return n.f.Name() }
func (n *notAReclaimer) IsEnabled() bool                          { return n.f.IsEnabled() }
func (n *notAReclaimer) IsRequested(task *TaskRun) bool           { return false }
func (n *notAReclaimer) NewTaskFeature(task *TaskRun) TaskFeature { return nil }
func (n *notAReclaimer) Initialise() error                        { return n.f.Initialise() }

func TestInitialiseSkipsDisabledFeatures(t *testing.T) {
	var calls []string
	if err := initialiseEnabledFeatures(fakeFeatures(&calls)); err != nil {
		t.Fatal(err)
	}
	if expected := []string{"Initialise a", "Initialise c", "Initialise d"}; !slices.Equal(calls, expected) {
		t.Errorf("Expected calls %q, got %q", expected, calls)
	}
}

func TestGarbageCollectionAsksEnabledFeaturesInStopOrder(t *testing.T) {
	origConfig, origFeatures := config, features
	t.Cleanup(func() { config, features = origConfig, origFeatures })
	config = &gwconfig.Config{TasksDir: t.TempDir()}

	var calls []string
	features = fakeFeatures(&calls)

	config.RequiredDiskSpaceMegabytes = 1
	if err := garbageCollection(false); err != nil {
		t.Fatal(err)
	}
	expected := []string{"RemoveUnusedContent c", "RemoveUnusedContent a", "ReclaimDiskSpace c", "ReclaimDiskSpace a"}
	if !slices.Equal(calls, expected) {
		t.Errorf("Expected calls %q, got %q", expected, calls)
	}

	config.RequiredDiskSpaceMegabytes = math.MaxUint32
	if err := garbageCollection(false); err == nil {
		t.Error("Expected an error when there is not enough free disk space after reclaiming")
	}
}

// A feature that fails to reclaim disk space doesn't stop the others, and only
// causes an error if there is still not enough free disk space.
func TestGarbageCollectionContinuesAfterReclaimError(t *testing.T) {
	origConfig, origFeatures := config, features
	t.Cleanup(func() { config, features = origConfig, origFeatures })
	config = &gwconfig.Config{TasksDir: t.TempDir()}

	var calls []string
	failure := errors.New("prune failed")
	features = []Feature{
		&fakeFeature{name: "mounts", enabled: true, calls: &calls},
		&fakeFeature{name: "d2g", enabled: true, calls: &calls, reclaimErr: failure},
	}

	config.RequiredDiskSpaceMegabytes = 1
	if err := garbageCollection(false); err != nil {
		t.Errorf("Expected no error when there is enough free disk space, got: %v", err)
	}
	if !slices.Contains(calls, "ReclaimDiskSpace mounts") {
		t.Errorf("Expected mounts to reclaim disk space after d2g failed, got calls %q", calls)
	}

	config.RequiredDiskSpaceMegabytes = math.MaxUint32
	if err := garbageCollection(false); !errors.Is(err, failure) {
		t.Errorf("Expected error to include %v, got: %v", failure, err)
	}
}

// MountsFeature.ReclaimDiskSpace evicts nothing if there is enough free disk
// space, and otherwise evicts all available caches, but not caches in use.
func TestMountsReclaimDiskSpace(t *testing.T) {
	origConfig := config
	origDirectoryCaches, origFileCaches := directoryCaches, fileCaches
	t.Cleanup(func() {
		config = origConfig
		directoryCaches, fileCaches = origDirectoryCaches, origFileCaches
	})
	config = &gwconfig.Config{Capacity: 1, TasksDir: t.TempDir()}

	newCache := func(name string, useCount int) *Cache {
		location := filepath.Join(t.TempDir(), name)
		if err := os.Mkdir(location, 0700); err != nil {
			t.Fatal(err)
		}
		return &Cache{Key: name, Location: location, UseCount: useCount, InUse: useCount > 0}
	}
	exists := func(c *Cache) bool {
		_, err := os.Stat(c.Location)
		return err == nil
	}

	for _, tc := range []struct {
		name       string
		requiredMB uint
		evicted    bool
	}{
		{"enough space", 1, false},
		{"not enough space", math.MaxUint32, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config.RequiredDiskSpaceMegabytes = tc.requiredMB
			file, dir, inUse := newCache("file", 0), newCache("dir", 0), newCache("in-use", 1)
			fileCaches = FileCacheMap{"file": file}
			directoryCaches = CacheMap{"dir": {dir}, "in-use": {inUse}}
			file.Owner = fileCaches
			dir.Owner, inUse.Owner = directoryCaches, directoryCaches

			if err := (&MountsFeature{}).ReclaimDiskSpace(false); err != nil {
				t.Fatal(err)
			}
			for _, c := range []*Cache{file, dir} {
				if exists(c) == tc.evicted {
					t.Errorf("Expected cache %v evicted to be %v", c.Key, tc.evicted)
				}
			}
			if !exists(inUse) {
				t.Error("Expected cache in use to be kept")
			}
		})
	}
}

// With mounts disabled, cache state is never loaded, so garbage collection
// must not touch the caches directory.
func TestGarbageCollectionWithMountsDisabled(t *testing.T) {
	origConfig, origFeatures := config, features
	origDirectoryCaches, origFileCaches := directoryCaches, fileCaches
	t.Cleanup(func() {
		config, features = origConfig, origFeatures
		directoryCaches, fileCaches = origDirectoryCaches, origFileCaches
	})

	config = &gwconfig.Config{
		CachesDir:                  t.TempDir(),
		Capacity:                   1,
		TasksDir:                   t.TempDir(),
		RequiredDiskSpaceMegabytes: 1,
	}
	config.EnableMounts = false
	leftover := filepath.Join(config.CachesDir, "leftover")
	if err := os.Mkdir(leftover, 0700); err != nil {
		t.Fatal(err)
	}
	directoryCaches, fileCaches = nil, nil
	features = []Feature{&MountsFeature{}}

	if err := initialiseEnabledFeatures(features); err != nil {
		t.Fatal(err)
	}
	if err := garbageCollection(false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(leftover); err != nil {
		t.Errorf("Expected %v to be kept with mounts disabled: %v", leftover, err)
	}
}

func TestInitialiseStopsAtFirstError(t *testing.T) {
	failure := errors.New("failure")
	var calls []string
	features := []Feature{
		&failingFeature{fakeFeature{name: "a", enabled: true, calls: &calls}, failure},
		&fakeFeature{name: "b", enabled: true, calls: &calls},
	}
	if err := initialiseEnabledFeatures(features); err != failure {
		t.Errorf("Expected error %v, got %v", failure, err)
	}
	if len(calls) != 0 {
		t.Errorf("Expected no further features to be initialised, got calls %q", calls)
	}
}

type failingFeature struct {
	fakeFeature
	err error
}

func (f *failingFeature) Initialise() error { return f.err }
