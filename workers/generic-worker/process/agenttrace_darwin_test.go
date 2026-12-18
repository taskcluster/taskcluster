//go:build multiuser

package process

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTraceHookAllowed(t *testing.T) {
	uid := uint32(os.Getuid())
	setup := func(t *testing.T) (script, outDir string) {
		t.Helper()
		base := t.TempDir()
		hookDir := filepath.Join(base, "hookdir")
		outDir = filepath.Join(hookDir, "traces")
		script = filepath.Join(hookDir, "script")
		if err := os.Mkdir(hookDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(outDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(script, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		// defeat umask
		for p, m := range map[string]os.FileMode{hookDir: 0o755, outDir: 0o700, script: 0o755} {
			if err := os.Chmod(p, m); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	chmod := func(p string, m os.FileMode) func(t *testing.T, script, outDir string) {
		return func(t *testing.T, script, outDir string) {
			t.Helper()
			path := map[string]string{"script": script, "hookdir": filepath.Dir(script), "outdir": outDir}[p]
			if err := os.Chmod(path, m); err != nil {
				t.Fatal(err)
			}
		}
	}
	fill := func(n int) func(t *testing.T, script, outDir string) {
		return func(t *testing.T, script, outDir string) {
			t.Helper()
			for i := range n {
				if err := os.WriteFile(filepath.Join(outDir, fmt.Sprint(i)), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	replaceWithSymlink := func(which string) func(t *testing.T, script, outDir string) {
		return func(t *testing.T, script, outDir string) {
			t.Helper()
			p := script
			if which == "outdir" {
				p = outDir
			}
			target := filepath.Join(t.TempDir(), "target")
			if err := os.Rename(p, target); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, p); err != nil {
				t.Fatal(err)
			}
		}
	}

	for _, tc := range []struct {
		name    string
		mutate  func(t *testing.T, script, outDir string)
		owner   uint32
		allowed bool
	}{
		{name: "ok", allowed: true},
		{name: "4 entries ok", mutate: fill(4), allowed: true},
		{name: "5 entries capped", mutate: fill(5)},
		{name: "6 entries capped", mutate: fill(6)},
		{name: "script group-writable", mutate: chmod("script", 0o775)},
		{name: "script world-writable", mutate: chmod("script", 0o757)},
		{name: "hook dir group-writable", mutate: chmod("hookdir", 0o775)},
		{name: "hook dir world-writable", mutate: chmod("hookdir", 0o757)},
		{name: "out dir group-writable", mutate: chmod("outdir", 0o770)},
		{name: "out dir world-writable", mutate: chmod("outdir", 0o707)},
		{name: "script symlink", mutate: replaceWithSymlink("script")},
		{name: "out dir symlink", mutate: replaceWithSymlink("outdir")},
		{name: "script missing", mutate: func(_ *testing.T, script, _ string) { _ = os.Remove(script) }},
		{name: "out dir missing", mutate: func(_ *testing.T, _, outDir string) { _ = os.Remove(outDir) }},
		{name: "script is a directory", mutate: func(_ *testing.T, script, _ string) {
			_ = os.Remove(script)
			_ = os.Mkdir(script, 0o755)
		}},
		{name: "wrong owner", owner: uid + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script, outDir := setup(t)
			if tc.mutate != nil {
				tc.mutate(t, script, outDir)
			}
			owner := uid
			if tc.owner != 0 {
				owner = tc.owner
			}
			err := traceHookAllowed(script, outDir, owner, agentTraceMaxFiles)
			if tc.allowed && err != nil {
				t.Fatalf("expected allowed, got %v", err)
			}
			if !tc.allowed && err == nil {
				t.Fatal("expected refusal, got allowed")
			}
		})
	}
}

func TestAgentTracePeerPID(t *testing.T) {
	dir, err := os.MkdirTemp("", "gwt")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	l, err := net.Listen("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err == nil {
			defer c.Close()
			time.Sleep(time.Second)
		}
	}()
	conn, err := net.Dial("unix", filepath.Join(dir, "s"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	tr := &agentTrace{conn: conn.(*net.UnixConn)}
	if got := tr.peerPID(); got != os.Getpid() {
		t.Fatalf("peer pid %d, want %d", got, os.Getpid())
	}
}

func TestAgentTraceStall(t *testing.T) {
	t.Setenv("GW_AGENT_TRACE_THRESHOLD", "50ms")
	if got := agentTraceThreshold(); got != 50*time.Millisecond {
		t.Skipf("threshold already initialised to %v", got)
	}
	base, err := os.MkdirTemp("", "gwt")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	_ = os.Chmod(base, 0o755)
	outDir := filepath.Join(base, "traces")
	script := filepath.Join(base, "hook")
	if err := os.Mkdir(outDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"hook args: $1 $2 $3\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(script, 0o755)
	oldScript, oldOut, oldUID := agentTraceScript, agentTraceOutDir, agentTraceOwnerUID
	agentTraceScript, agentTraceOutDir, agentTraceOwnerUID = script, outDir, uint32(os.Getuid())
	defer func() { agentTraceScript, agentTraceOutDir, agentTraceOwnerUID = oldScript, oldOut, oldUID }()

	l, err := net.Listen("unix", filepath.Join(base, "s"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 1)
		_, _ = c.Read(buf)
		time.Sleep(400 * time.Millisecond)
		_, _ = c.Write([]byte{HandshakeAckByte})
		time.Sleep(time.Second)
	}()
	conn, err := net.Dial("unix", filepath.Join(base, "s"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	tr := startAgentTrace(conn.(*net.UnixConn), time.Now())
	buf := make([]byte, 1)
	_, err = conn.Read(buf)
	tr.ack(time.Now(), err)

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		entries, _ := os.ReadDir(outDir)
		if len(entries) == 1 {
			data, _ := os.ReadFile(filepath.Join(outDir, entries[0].Name()))
			s := string(data)
			if strings.Contains(s, "ack_after=") && strings.Contains(s, "hook args: ") {
				want := fmt.Sprintf("-pid%d.txt", os.Getpid())
				if !strings.HasSuffix(entries[0].Name(), want) {
					t.Fatalf("trace file %q, want suffix %q", entries[0].Name(), want)
				}
				t.Logf("%s:\n%s", entries[0].Name(), s)
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	entries, _ := os.ReadDir(outDir)
	t.Fatalf("trace not complete; entries: %v", entries)
}
