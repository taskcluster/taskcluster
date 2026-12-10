package main

import (
	"fmt"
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

// garbageCollection frees disk space before the worker claims tasks, by
// asking each enabled feature that holds resources on the worker to reclaim
// disk space. Features are asked in the order task features are stopped (the
// reverse of the features list), so for example D2G prunes docker before
// Mounts evicts caches. It returns an error if there is still not enough free
// disk space afterwards.
func garbageCollection(tasksRunning bool) error {
	for i := len(features) - 1; i >= 0; i-- {
		feature := features[i]
		reclaimer, ok := feature.(DiskSpaceReclaimer)
		if !ok || !feature.IsEnabled() {
			continue
		}
		if err := reclaimer.ReclaimDiskSpace(tasksRunning); err != nil {
			return fmt.Errorf("feature %v could not reclaim disk space: %w", feature.Name(), err)
		}
	}
	currentFreeSpace, err := freeDiskSpaceBytes(config.TasksDir)
	if err != nil {
		return fmt.Errorf("could not calculate free disk space in dir %v due to error %#v", config.TasksDir, err)
	}
	if currentFreeSpace < requiredSpaceBytes() {
		return fmt.Errorf("not able to free up enough disk space - require %v bytes, but only have %v bytes - and nothing left to delete", requiredSpaceBytes(), currentFreeSpace)
	}
	return nil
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
