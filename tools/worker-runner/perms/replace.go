package perms

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
)

// replaceWithPrivateFile writes content to a new file that is private from
// the moment it is created (see createPrivate), then renames it over
// filename. Nothing is ever written to an existing file, so anything that
// already has it open never sees the new content, and nothing is written at
// all unless the private file could be created.
func replaceWithPrivateFile(filename string, content []byte, allowSystem bool) (err error) {
	if filename == "" {
		// regression check for
		// https://bugzilla.mozilla.org/show_bug.cgi?id=1594353
		panic("empty filename passed to replaceWithPrivateFile")
	}

	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		return fmt.Errorf("could not generate a temporary file name: %w", err)
	}
	tempFilename := filename + ".tmp-" + hex.EncodeToString(suffix)

	f, err := createPrivate(tempFilename, allowSystem)
	if err != nil {
		return fmt.Errorf("could not create %s: %w", tempFilename, err)
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tempFilename)
		}
	}()

	_, err = f.Write(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("could not write to %s: %w", tempFilename, err)
	}

	if err = os.Rename(tempFilename, filename); err != nil {
		return fmt.Errorf("could not replace %s: %w", filename, err)
	}
	return nil
}
