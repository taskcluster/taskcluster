package main

import (
	"errors"
	"fmt"
	"slices"
)

// A resource is something that can be deleted. Rating provides an indication
// of how "valuable" it is. A higher value means it should be preserved in
// favour of a resource with a lower rating.
type Resource interface {
	Rating() float64
	Evict(taskMount *TaskMount) error
}

// Resources is a type that can be sorted in order to establish in which order
// resources should be evicted.
type Resources []Resource

// Implement sort.Interface to sort by deletion order.
func (r Resources) Len() int {
	return len(r)
}

func (r Resources) Less(i, j int) bool {
	return r[i].Rating() < r[j].Rating()
}

func (r Resources) Swap(i, j int) {
	r[i], r[j] = r[j], r[i]
}

// garbageCollection frees disk space before the worker claims tasks. Each
// enabled feature that holds resources on the worker first removes content of
// no use, and then, if there is not enough free disk space, deletes content
// that is still of use. Features are asked in the order task features are
// stopped (the reverse of the features list), so for example D2G prunes docker
// before Mounts evicts caches. A feature that fails to reclaim disk space
// doesn't stop the others from trying, but garbageCollection still returns an
// error, since the feature may be out of space on a filesystem other than
// config.TasksDir (e.g. a separate docker data-root). It also returns an error
// if there is still not enough free disk space in config.TasksDir afterwards.
func garbageCollection(tasksRunning bool) error {
	type reclaimer struct {
		DiskSpaceReclaimer
		name string
	}
	var reclaimers []reclaimer
	for _, feature := range slices.Backward(features) {
		if r, ok := feature.(DiskSpaceReclaimer); ok && feature.IsEnabled() {
			reclaimers = append(reclaimers, reclaimer{r, feature.Name()})
		}
	}
	for _, r := range reclaimers {
		r.RemoveUnusedContent()
	}
	var errs []error
	for _, r := range reclaimers {
		if err := r.ReclaimDiskSpace(tasksRunning); err != nil {
			errs = append(errs, fmt.Errorf("feature %v could not reclaim disk space: %w", r.name, err))
		}
	}
	currentFreeSpace, err := freeDiskSpaceBytes(config.TasksDir)
	if err != nil {
		errs = append(errs, fmt.Errorf("could not calculate free disk space in dir %v due to error %#v", config.TasksDir, err))
	} else if currentFreeSpace < requiredSpaceBytes() {
		errs = append(errs, fmt.Errorf("not able to free up enough disk space - require %v bytes, but only have %v bytes - and nothing left to delete", requiredSpaceBytes(), currentFreeSpace))
	}
	return errors.Join(errs...)
}

// enoughFreeDiskSpace reports whether config.TasksDir has the required free
// disk space.
func enoughFreeDiskSpace() (bool, error) {
	currentFreeSpace, err := freeDiskSpaceBytes(config.TasksDir)
	if err != nil {
		return false, fmt.Errorf("could not calculate free disk space in dir %v due to error %#v", config.TasksDir, err)
	}
	return currentFreeSpace >= requiredSpaceBytes(), nil
}

func requiredSpaceBytes() uint64 {
	// note it used to be:
	// uint64(config.RequiredDiskSpaceMegabytes * 1024 * 1024)
	// but then it overflows on 32 bit systems
	return uint64(config.RequiredDiskSpaceMegabytes) * 1024 * 1024
}
