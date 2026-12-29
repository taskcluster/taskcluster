package safefs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// CheckPathList checks that only privileged accounts can add programs to the
// directories in list, a PATH-style list such as the value of the PATH
// environment variable. Each directory must pass CheckDir. A directory that
// doesn't exist passes if the nearest existing directory above it passes
// CheckDir, since nobody else could then create it.
//
// Relative entries are refused, since they are found from the current
// directory, which changes, and so are entries containing "..", which would
// be checked as cleaned but searched as written, through any symlinks. So are empty entries on posix, where shells treat
// them as the current directory; Windows ignores them.
func CheckPathList(list string) error {
	seen := map[string]bool{}
	for _, entry := range filepath.SplitList(list) {
		if entry == "" && runtime.GOOS == "windows" {
			continue
		}
		if seen[entry] {
			continue
		}
		seen[entry] = true
		if err := checkPathEntry(entry); err != nil {
			return fmt.Errorf("PATH entry %q: %w", entry, err)
		}
	}
	return nil
}

func checkPathEntry(entry string) error {
	if !filepath.IsAbs(entry) {
		return errors.New("not an absolute path")
	}
	if slices.Contains(strings.FieldsFunc(entry, func(r rune) bool { return os.IsPathSeparator(uint8(r)) }), "..") {
		return errors.New(`contains ".."`)
	}
	dir := filepath.Clean(entry)
	for {
		_, err := os.Lstat(dir)
		if !errors.Is(err, fs.ErrNotExist) {
			// Any other error is reported by CheckDir.
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	err := CheckDir(dir)
	if err != nil && dir != filepath.Clean(entry) {
		return fmt.Errorf("does not exist: %w", err)
	}
	return err
}
