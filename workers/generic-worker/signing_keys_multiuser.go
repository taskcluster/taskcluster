//go:build multiuser

package main

import (
	"fmt"

	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/safefs"
)

// checkKeyDir checks that unprivileged users can't create or replace keys in
// dir, before any key is written there.
func checkKeyDir(dir string) error {
	if err := safefs.CheckDir(dir); err != nil {
		return fmt.Errorf("refusing to write Chain of Trust keys to %v, since it isn't protected from unprivileged users: %w", dir, err)
	}
	return nil
}

// checkPrivateKey checks a key that has just been written, with the same
// check the worker makes before using it.
func checkPrivateKey(path string) error {
	if err := safefs.CheckPrivateFile(path); err != nil {
		return fmt.Errorf("the worker won't be able to use Chain of Trust key %v, since it isn't protected from unprivileged users (keys must be created as root, or as an Administrator on Windows): %w", path, err)
	}
	return nil
}
