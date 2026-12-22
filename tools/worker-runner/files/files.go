package files

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/taskcluster/taskcluster/v120/tools/worker-runner/perms"
)

// ExtractAll writes the given files to disk. Every file is created new,
// readable only by the current user (and, on Windows, Local System and the
// Administrators group), and renamed into place, replacing anything at its
// path. Directories created along the way are private in the same way.
func ExtractAll(files []File) error {
	for _, f := range files {
		err := f.extract()
		if err != nil {
			return fmt.Errorf("error extracting file %v: %v", f.Path, err)
		}
	}
	return nil
}

// originally copied from
// https://github.com/taskcluster/generic-worker/blob/01b581bfac21167dbd90a88ac0f81fd952cc0a64/aws.go

type File struct {
	Description string `json:"description"`
	Path        string `json:"path"`
	Content     string `json:"content"`
	Encoding    string `json:"encoding"`
	Format      string `json:"format"`
}

func (f File) extract() error {
	if f.Path == "" {
		return errors.New("worker file has no path")
	}
	switch f.Format {
	case "file":
		return f.extractFile()
	case "zip":
		return f.extractZip()
	default:
		return errors.New("Unknown file format " + f.Format + " in worker files")
	}
}

func (f File) decode() ([]byte, error) {
	switch f.Encoding {
	case "base64":
		return base64.StdEncoding.DecodeString(f.Content)
	default:
		return nil, errors.New("Unsupported encoding " + f.Encoding + " for worker file")
	}
}

func (f File) extractFile() error {
	data, err := f.decode()
	if err != nil {
		return err
	}
	log.Printf("Writing %v to path %v", f.Description, f.Path)
	err = mkdirAllPrivate(filepath.Dir(f.Path))
	if err != nil {
		return err
	}
	return perms.WritePrivateFileForService(f.Path, data)
}

func (f File) extractZip() error {
	data, err := f.decode()
	if err != nil {
		return err
	}
	log.Printf("Unzipping %v to path %v", f.Description, f.Path)
	return unzip(data, f.Path)
}

// mkdirAllPrivate is like os.MkdirAll, but creates each missing directory
// with perms.MkdirPrivateForService. Existing directories are left as they
// are.
func mkdirAllPrivate(path string) error {
	info, err := os.Stat(path)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory", path)
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	parent := filepath.Dir(path)
	if parent != path {
		if err := mkdirAllPrivate(parent); err != nil {
			return err
		}
	}
	err = perms.MkdirPrivateForService(path)
	if err != nil && errors.Is(err, os.ErrExist) {
		// created concurrently; check it is a directory
		info, statErr := os.Stat(path)
		if statErr == nil && info.IsDir() {
			return nil
		}
	}
	return err
}

// mkdirPrivateNoFollow ensures that path is a directory, creating it with
// perms.MkdirPrivateForService if it does not exist, and failing if it is a
// symlink or anything else that is not a directory.
func mkdirPrivateNoFollow(path string) error {
	info, err := os.Lstat(path)
	if err == nil {
		switch {
		case info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0:
			// os.Lstat reports Windows junctions as irregular
			return fmt.Errorf("%s is a symlink or junction; refusing to follow it", path)
		case !info.IsDir():
			return fmt.Errorf("%s exists and is not a directory", path)
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return perms.MkdirPrivateForService(path)
}

// unzip extracts the in-memory zip archive b into the directory dest. dest
// itself must not be a symlink, each entry must be a relative path inside
// dest, and no directory between dest and an entry may be an existing
// symlink. Modes stored in the archive are ignored.
func unzip(b []byte, dest string) error {
	r, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return err
	}

	dest = filepath.Clean(dest)
	err = mkdirAllPrivate(filepath.Dir(dest))
	if err != nil {
		return err
	}
	err = mkdirPrivateNoFollow(dest)
	if err != nil {
		return err
	}

	for _, zf := range r.File {
		if err := extractZipEntry(zf, dest); err != nil {
			return err
		}
	}
	return nil
}

func extractZipEntry(zf *zip.File, dest string) error {
	name := filepath.FromSlash(zf.Name)
	if !filepath.IsLocal(name) {
		return fmt.Errorf("illegal file path in zip: %s", zf.Name)
	}
	name = filepath.Clean(name)

	// create (or check) each directory between dest and the entry, without
	// following symlinks
	dirs := []string{}
	for d := filepath.Dir(name); d != "."; d = filepath.Dir(d) {
		dirs = append([]string{d}, dirs...)
	}
	for _, d := range dirs {
		if err := mkdirPrivateNoFollow(filepath.Join(dest, d)); err != nil {
			return err
		}
	}

	path := filepath.Join(dest, name)
	if zf.FileInfo().IsDir() {
		return mkdirPrivateNoFollow(path)
	}

	if !zf.Mode().IsRegular() {
		return fmt.Errorf("zip entry %s is not a regular file or directory", zf.Name)
	}

	rc, err := zf.Open()
	if err != nil {
		return err
	}
	err = perms.CopyToPrivateFileForService(path, rc)
	if closeErr := rc.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("could not extract %s from zip: %w", zf.Name, err)
	}
	return nil
}
