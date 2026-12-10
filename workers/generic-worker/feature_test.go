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
	name    string
	enabled bool
	calls   *[]string
}

func (f *fakeFeature) Name() string                             { return f.name }
func (f *fakeFeature) IsEnabled() bool                          { return f.enabled }
func (f *fakeFeature) IsRequested(task *TaskRun) bool           { return false }
func (f *fakeFeature) NewTaskFeature(task *TaskRun) TaskFeature { return nil }

func (f *fakeFeature) Initialise() error {
	*f.calls = append(*f.calls, "Initialise "+f.name)
	return nil
}

func (f *fakeFeature) ReclaimDiskSpace(tasksRunning bool) error {
	*f.calls = append(*f.calls, "ReclaimDiskSpace "+f.name)
	return nil
}

func fakeFeatures(calls *[]string) []Feature {
	return []Feature{
		&fakeFeature{name: "a", enabled: true, calls: calls},
		&fakeFeature{name: "b", enabled: false, calls: calls},
		&fakeFeature{name: "c", enabled: true, calls: calls},
	}
}

func TestInitialiseSkipsDisabledFeatures(t *testing.T) {
	var calls []string
	if err := initialiseEnabledFeatures(fakeFeatures(&calls)); err != nil {
		t.Fatal(err)
	}
	if expected := []string{"Initialise a", "Initialise c"}; !slices.Equal(calls, expected) {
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
	if expected := []string{"ReclaimDiskSpace c", "ReclaimDiskSpace a"}; !slices.Equal(calls, expected) {
		t.Errorf("Expected calls %q, got %q", expected, calls)
	}

	config.RequiredDiskSpaceMegabytes = math.MaxUint32
	if err := garbageCollection(false); err == nil {
		t.Error("Expected an error when there is not enough free disk space after reclaiming")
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
