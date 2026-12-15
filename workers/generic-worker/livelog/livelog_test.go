package livelog

import (
	"fmt"
	"go/build"
	"io"
	"net/http"
	"net/http/httputil"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	tchttputil "github.com/taskcluster/taskcluster/v120/internal/httputil"
)

func TestLiveLog(t *testing.T) {
	executable := absExecutable(t, "livelog")
	ll, err := New(executable, 34567, 34568)
	// Do defer before checking err since err could be a different error and
	// process may have already started up.
	//
	// TODO: Think about if there is a better way to handle this, e.g. with a
	// callback function or the method itself killing the process if there is
	// an error after process is started up, etc.
	defer func() {
		err := ll.Terminate()
		if err != nil {
			t.Fatalf("Failed to terminate livelog process:\n%s", err)
		}
	}()
	if err != nil {
		t.Fatalf("Could not initiate livelog process:\n%s", err)
	}
	_, err = fmt.Fprintln(ll.LogWriter, "Test line")
	if err != nil {
		t.Fatalf("Could not write test line to livelog:\n%s", err)
	}
	// This is required since livelog does not open the GET port until it first
	// writes data to it, which probably should be fixed in the livelog
	// codebase. Ideally it would serve both ports on initialisation, not
	// requiring data to be PUT first.
	err = tchttputil.WaitForLocalTCPListener(ll.GETPort, time.Minute*1)
	if err != nil {
		t.Fatalf("%s", err)
	}
	resp, err := http.Get(ll.GetURL)
	if err != nil {
		t.Fatalf("Could not GET livelog from URL %s:\n%s", ll.GetURL, err)
	}
	defer resp.Body.Close()
	ll.LogWriter.Close()
	rawResp, err := httputil.DumpResponse(resp, true)
	if err != nil {
		t.Fatalf("Could not read HTTP response from URL %s:\n%s", ll.GetURL, err)
	}
	respString, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("Could not read HTTP body from URL %s:\n%s", ll.GetURL, err)
	}
	if string(respString) != "Test line\n" {
		t.Fatalf("Live log feed did not match data written:\n%q != %q\nGET url: %s\nFull Response:\n%s", string(respString), "Test line\n", ll.GetURL, string(rawResp))
	}
}

// absExecutable returns the absolute path of the named program, found in PATH,
// or else where go install puts it.
func absExecutable(t *testing.T, name string) string {
	t.Helper()
	if path, err := exec.LookPath(name); err == nil {
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(build.Default.GOPATH, "bin", name)
}

func TestLiveLogRelativeExecutableRefused(t *testing.T) {
	if _, err := New("livelog", 34567, 34568); err == nil {
		t.Fatal("New didn't refuse a non-absolute executable")
	}
}
