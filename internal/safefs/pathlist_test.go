package safefs

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func pathList(entries ...string) string {
	return strings.Join(entries, string(os.PathListSeparator))
}

func TestCheckPathList(t *testing.T) {
	d := trustedTempDir(t)
	bin := filepath.Join(d, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	list := pathList(bin, d, filepath.Join(d, "missing"), filepath.Join(d, "missing", "too"), bin)
	if err := CheckPathList(list); err != nil {
		t.Fatalf("CheckPathList(%q): %v", list, err)
	}
	if err := CheckPathList(""); err != nil {
		t.Fatalf("CheckPathList(\"\"): %v", err)
	}
}

func TestCheckPathListWritableDir(t *testing.T) {
	d := trustedTempDir(t)
	open := filepath.Join(d, "open")
	if err := os.Mkdir(open, 0o700); err != nil {
		t.Fatal(err)
	}
	restrictToTrusted(t, open)
	letOthersCreate(t, open)
	wantInsecure(t, CheckPathList(pathList(d, open)), open)
}

func TestCheckPathListMissingDirOthersCouldCreate(t *testing.T) {
	d := trustedTempDir(t)
	open := filepath.Join(d, "open")
	if err := os.Mkdir(open, 0o700); err != nil {
		t.Fatal(err)
	}
	restrictToTrusted(t, open)
	letOthersCreate(t, open)
	missing := filepath.Join(open, "missing", "bin")
	err := CheckPathList(pathList(d, missing))
	wantInsecure(t, err, open)
	if !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("error doesn't say %v is missing: %v", missing, err)
	}
}

func TestCheckPathListRelative(t *testing.T) {
	d := trustedTempDir(t)
	for _, entry := range []string{".", "bin", filepath.Join("..", "bin")} {
		if err := CheckPathList(pathList(d, entry)); err == nil {
			t.Errorf("relative PATH entry %q was accepted", entry)
		}
	}
}

func TestCheckPathListDotDot(t *testing.T) {
	d := trustedTempDir(t)
	sep := string(filepath.Separator)
	if err := CheckPathList(d + sep + ".." + sep + filepath.Base(d)); err == nil {
		t.Fatal(`PATH entry containing ".." was accepted`)
	}
}

func TestCheckPathListEmptyEntry(t *testing.T) {
	d := trustedTempDir(t)
	err := CheckPathList(pathList(d, ""))
	if runtime.GOOS == "windows" {
		if err != nil {
			t.Fatalf("empty PATH entry was refused on Windows: %v", err)
		}
		return
	}
	if err == nil {
		t.Fatal("empty PATH entry was accepted")
	}
}
