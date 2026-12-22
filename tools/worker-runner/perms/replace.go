package perms

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// renameRetryDelays are the pauses between attempts to rename the new file
// over the old one, when an attempt fails for a reason that may be transient
// (see isTransientRenameError): about 5 seconds in all.
var renameRetryDelays = []time.Duration{
	50 * time.Millisecond,
	100 * time.Millisecond,
	200 * time.Millisecond,
	400 * time.Millisecond,
	800 * time.Millisecond,
	1600 * time.Millisecond,
	2000 * time.Millisecond,
}

// replaceWithPrivateFile writes everything read from content to a new file that is private from
// the moment it is created (see createPrivate), then renames it over
// filename. Nothing is ever written to an existing file, so anything that
// already has it open never sees the new content, and nothing is written at
// all unless the private file could be created.
func replaceWithPrivateFile(filename string, content io.Reader, forService bool) (err error) {
	if filename == "" {
		// regression check for
		// https://bugzilla.mozilla.org/show_bug.cgi?id=1594353
		panic("empty filename passed to replaceWithPrivateFile")
	}

	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		return fmt.Errorf("could not generate a temporary file name: %w", err)
	}
	// a short name, so it is valid whenever filename is
	tempFilename := filepath.Join(filepath.Dir(filename), ".tmp-"+hex.EncodeToString(suffix))

	f, err := createPrivate(tempFilename, forService)
	if err != nil {
		return fmt.Errorf("could not create %s: %w", tempFilename, err)
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tempFilename)
		}
	}()

	_, err = io.Copy(f, content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("could not write to %s: %w", tempFilename, err)
	}

	if err = renameRetrying(tempFilename, filename); err != nil {
		return fmt.Errorf("could not replace %s: %w", filename, err)
	}
	return nil
}

// renameRetrying renames oldpath to newpath, retrying for a while if
// something else briefly has newpath open in a way that prevents replacing it.
func renameRetrying(oldpath, newpath string) error {
	err := os.Rename(oldpath, newpath)
	for _, delay := range renameRetryDelays {
		if err == nil || !isTransientRenameError(err) {
			return err
		}
		time.Sleep(delay)
		err = os.Rename(oldpath, newpath)
	}
	return err
}
