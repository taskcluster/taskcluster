//go:build multiuser && (darwin || linux)

package main

import "os"

// mkdirTraversable creates dir so that everyone can read and pass through it,
// but only root can change it.
func mkdirTraversable(dir string) error {
	return os.Mkdir(dir, 0755)
}
