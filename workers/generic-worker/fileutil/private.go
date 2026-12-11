package fileutil

import (
	"fmt"
	"io"
	"os"

	"github.com/taskcluster/taskcluster/v118/internal/slugid"
)

// WritePrivateFile writes data to filename so that it is only accessible to
// the worker (0600 on posix; owned by, and only accessible to, the
// Administrators group on Windows). The data is written to a new file that is
// private from the moment it is created, which is then renamed over filename.
func WritePrivateFile(filename string, data []byte) (err error) {
	tempFilename := filename + "-" + slugid.Nice()
	f, err := createPrivate(tempFilename)
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tempFilename)
		}
	}()
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("failed to write to temp file: %w", err)
	}
	if err = os.Rename(tempFilename, filename); err != nil {
		return fmt.Errorf("failed to rename temp file: %w", err)
	}
	return nil
}

// WriteToPrivateFileAsJSON is like WriteToFileAsJSON, but writes the file with
// WritePrivateFile.
func WriteToPrivateFileAsJSON(obj any, filename string) error {
	jsonBytes, err := marshalForFile(obj, filename)
	if err != nil {
		return err
	}
	return WritePrivateFile(filename, jsonBytes)
}

// CopyToPrivateFile copies the regular file src to dst, writing dst with
// WritePrivateFile.
func CopyToPrivateFile(dst, src string) error {
	source, err := OpenRegularFile(src)
	if err != nil {
		return err
	}
	defer source.Close()
	data, err := io.ReadAll(source)
	if err != nil {
		return fmt.Errorf("could not read %v: %w", src, err)
	}
	return WritePrivateFile(dst, data)
}
