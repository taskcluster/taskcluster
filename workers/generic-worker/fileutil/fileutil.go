package fileutil

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/mholt/archives"
	"github.com/taskcluster/taskcluster/v118/internal/slugid"
	"github.com/taskcluster/taskcluster/v118/workers/generic-worker/safefs"
)

func WriteToFileAsJSON(obj any, filename string) error {
	jsonBytes, err := marshalForFile(obj, filename)
	if err != nil {
		return err
	}
	tempFilename := filename + "-" + slugid.Nice()
	if err := os.WriteFile(tempFilename, jsonBytes, 0644); err != nil {
		return fmt.Errorf("failed to write to temp file: %w", err)
	}
	if err := os.Rename(tempFilename, filename); err != nil {
		return fmt.Errorf("failed to rename temp file: %w", err)
	}
	return nil
}

// marshalForFile returns obj as indented JSON with a trailing newline, logging
// that it is about to be saved to filename.
func marshalForFile(obj any, filename string) ([]byte, error) {
	jsonBytes, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(filename) {
		absPath, err := filepath.Abs(filename)
		if err != nil {
			log.Printf("Saving file %v (unknown absolute path: %v)", filename, err)
		} else {
			log.Printf("Saving file %v (absolute path: %v)", filename, absPath)
		}
	} else {
		log.Printf("Saving file %v", filename)
	}
	return append(jsonBytes, '\n'), nil
}

func CalculateSHA256(file string) (hash string, err error) {
	rawContent, err := os.Open(file)
	if err != nil {
		return
	}
	defer rawContent.Close()
	hasher := sha256.New()
	_, err = io.Copy(hasher, rawContent)
	if err != nil {
		panic(err)
	}
	hash = hex.EncodeToString(hasher.Sum(nil))
	return
}

func OpenRegularFile(src string) (*os.File, error) {
	source, err := os.OpenFile(src, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	sourceFileStat, err := source.Stat()
	if err != nil {
		source.Close()
		return nil, err
	}
	if !sourceFileStat.Mode().IsRegular() {
		source.Close()
		return nil, fmt.Errorf("cannot read %s: it is not a regular file", src)
	}
	return source, nil
}

func Copy(dst, src string) (nBytes int64, err error) {
	source, err := OpenRegularFile(src)
	if err != nil {
		return
	}
	closeFile := func(file *os.File) {
		err2 := file.Close()
		if err == nil {
			err = err2
		}
	}
	defer closeFile(source)

	destination, err := safefs.Create(dst, 0666)
	if err != nil {
		return
	}
	defer closeFile(destination)
	nBytes, err = io.Copy(destination, source)
	return
}

func CatFile(src string, dst io.Writer) error {
	source, err := OpenRegularFile(src)
	if err != nil {
		return err
	}
	defer source.Close()

	_, err = io.Copy(dst, source)
	return err
}

func openRoot(root, path string) (*os.Root, string, error) {
	name, err := filepath.Rel(root, path)
	if err != nil {
		return nil, "", err
	}
	r, err := os.OpenRoot(root)
	return r, name, err
}

func CreateFile(root, file string) (*os.File, error) {
	r, name, err := openRoot(root, file)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.Create(name)
}

func CreateDir(root, dir string) error {
	r, name, err := openRoot(root, dir)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.MkdirAll(name, 0700); err != nil {
		return fmt.Errorf("cannot create directory %v: %w", dir, err)
	}
	return nil
}

func Unarchive(source, root, destination, format string) error {
	r, name, err := openRoot(root, destination)
	if err != nil {
		return err
	}
	defer r.Close()

	dest, err := r.OpenRoot(name)
	if err != nil {
		return err
	}
	defer dest.Close()

	f, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("opening archive %v: %w", source, err)
	}
	defer f.Close()

	// Identify the archive format using the format string as a filename
	// hint (the actual source files have random slugid names with no
	// extension). Identify also validates the stream content matches.
	detected, stream, err := archives.Identify(context.Background(), "archive."+format, f)
	if err != nil {
		return fmt.Errorf("unsupported or unrecognized archive format %v: %w", format, err)
	}

	extractor, ok := detected.(archives.Extractor)
	if !ok {
		return fmt.Errorf("format %v does not support extraction", format)
	}

	cleanDest := filepath.Clean(destination) + string(os.PathSeparator)

	return extractor.Extract(context.Background(), stream, func(ctx context.Context, info archives.FileInfo) error {
		destPath := filepath.Join(destination, info.NameInArchive)

		// Prevent path traversal (zip-slip)
		if !strings.HasPrefix(destPath, cleanDest) && destPath != filepath.Clean(destination) {
			return fmt.Errorf("illegal file path in archive: %s", info.NameInArchive)
		}
		name, err := filepath.Rel(destination, destPath)
		if err != nil {
			return err
		}

		if info.IsDir() {
			return dest.MkdirAll(name, info.Mode().Perm()|0700)
		}

		if info.LinkTarget != "" {
			if err := dest.MkdirAll(filepath.Dir(name), 0755); err != nil {
				return err
			}
			if info.Mode()&fs.ModeSymlink != 0 {
				// Validate symlink target resolves within destination to prevent path traversal
				resolvedTarget := filepath.Clean(filepath.Join(filepath.Dir(destPath), info.LinkTarget))
				if !strings.HasPrefix(resolvedTarget, cleanDest) && resolvedTarget != filepath.Clean(destination) {
					return fmt.Errorf("illegal symlink target in archive: %s -> %s", info.NameInArchive, info.LinkTarget)
				}
				return dest.Symlink(info.LinkTarget, name)
			}
			// Hardlink - validate target resolves within destination to prevent path traversal
			hardlinkTarget := filepath.Clean(filepath.Join(destination, info.LinkTarget))
			if !strings.HasPrefix(hardlinkTarget, cleanDest) && hardlinkTarget != filepath.Clean(destination) {
				return fmt.Errorf("illegal hardlink target in archive: %s -> %s", info.NameInArchive, info.LinkTarget)
			}
			hardlinkName, err := filepath.Rel(destination, hardlinkTarget)
			if err != nil {
				return err
			}
			return dest.Link(hardlinkName, name)
		}

		if err := dest.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return err
		}

		inFile, err := info.Open()
		if err != nil {
			return err
		}
		defer inFile.Close()

		// os.Root rejects setuid, setgid and sticky bits
		outFile, err := dest.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			return err
		}
		defer outFile.Close()

		_, err = io.Copy(outFile, inFile)
		return err
	})
}
