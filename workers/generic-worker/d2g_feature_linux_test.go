package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/taskcluster/taskcluster/v120/tools/d2g"
	"github.com/taskcluster/taskcluster/v120/tools/d2g/dockerworker"
	"github.com/taskcluster/taskcluster/v120/workers/generic-worker/process"
)

func TestD2GImagePull(t *testing.T) {
	const (
		pull    = "pull registry.example.org/team/image:latest\n"
		timeout = `echo 'Error response from daemon: Get "https://registry.example.org/v2/": net/http: request canceled (Client.Timeout exceeded while awaiting headers)' >&2; exit 1`
	)
	for _, tc := range []struct {
		name      string
		script    string
		artifact  bool
		abort     bool
		wantCalls string
		wantError string
	}{
		{
			name: "retry timeout and inspect the successful digest",
			script: `if [ ! -f attempted ]; then
	: > attempted
	` + timeout + `
fi
if [ "$1" = pull ]; then echo 'Digest: sha256:abc'; else echo 'sha256:def'; fi`,
			wantCalls: pull + pull + "image inspect --format={{.Id}} registry.example.org/team/image@sha256:abc\n",
		},
		{
			name:      "bounded retries",
			script:    `echo 'connection reset by peer' >&2; exit 1`,
			wantCalls: pull + pull + pull,
			wantError: "connection reset by peer",
		},
		{
			name:      "unknown image",
			script:    `echo 'manifest unknown' >&2; exit 1`,
			wantCalls: pull,
			wantError: "manifest unknown",
		},
		{
			name:      "access denied",
			script:    `echo 'pull access denied for team/image' >&2; exit 1`,
			wantCalls: pull,
			wantError: "pull access denied",
		},
		{
			name:      "abort during backoff",
			script:    timeout,
			abort:     true,
			wantCalls: pull,
			wantError: "worker shutting down",
		},
		{
			name:      "no retries for artifact loads",
			script:    timeout,
			artifact:  true,
			wantCalls: "load --quiet\n",
			wantError: "Client.Timeout",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			t.Setenv("PATH", dir)
			script := "#!/bin/sh\necho \"$*\" >> calls\n" + tc.script + "\n"
			if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0755); err != nil {
				t.Fatal(err)
			}
			image := d2g.DockerImageName("registry.example.org/team/image:latest")
			task := &TaskRun{
				Status:              claimed,
				Context:             &TaskContext{TaskDir: dir},
				D2GInfo:             &d2g.ConversionInfo{Image: &image},
				DockerWorkerPayload: &dockerworker.DockerWorkerPayload{},
				pd:                  &process.PlatformData{},
				logWriter:           io.Discard,
			}
			task.StatusManager = &TaskStatusManager{task: task}
			if tc.artifact {
				task.D2GInfo.ImageArtifactPath = "/dev/null"
				task.D2GInfo.ImageArtifactSHA256 = "artifact"
			}
			synctest.Test(t, func(t *testing.T) {
				cmd, err := process.NewCommandNoOutputStreams([]string{"docker", "run", "__D2G_IMAGE_ID__"}, dir, nil, task.pd)
				if err != nil {
					t.Fatal(err)
				}
				task.Commands = []*process.Command{cmd}
				if tc.abort {
					time.AfterFunc(500*time.Millisecond, func() {
						if err := task.StatusManager.Abort(executionError(workerShutdown, aborted, errors.New(tc.wantError))); err != nil {
							t.Error(err)
						}
					})
				}
				start := time.Now()
				loadErr := (&D2GFeature{}).NewTaskFeature(task).Start()
				if tc.wantError == "" {
					if loadErr != nil {
						t.Errorf("unexpected error: %v", loadErr)
					} else if cmd.Args[2] != "def" || time.Since(start) == 0 {
						t.Errorf("expected backoff and resolved image ID, got %v after %v", cmd.Args, time.Since(start))
					}
				} else if loadErr == nil || !strings.Contains(loadErr.Error(), tc.wantError) {
					t.Errorf("expected error containing %q, got %v", tc.wantError, loadErr)
				}
				if tc.abort && time.Since(start) != 500*time.Millisecond {
					t.Errorf("expected abort to interrupt the wait, elapsed %v", time.Since(start))
				}
			})
			calls, err := os.ReadFile("calls")
			if err != nil {
				t.Fatal(err)
			}
			if string(calls) != tc.wantCalls {
				t.Errorf("expected docker calls %q, got %q", tc.wantCalls, calls)
			}
		})
	}
}
