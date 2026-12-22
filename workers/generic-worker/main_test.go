package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mcuadros/go-defaults"
	"github.com/stretchr/testify/require"
	"github.com/taskcluster/taskcluster/v120/internal/mocktc"
	"github.com/taskcluster/taskcluster/v120/internal/slugid"
)

// Test failure should resolve as "failed"
func TestFailureResolvesAsFailure(t *testing.T) {
	setup(t)
	payload := GenericWorkerPayload{
		Command:    returnExitCode(1),
		MaxRunTime: 10,
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)

	_ = submitAndAssert(t, td, payload, "failed", "failed")
}

func TestIdleWithoutCrash(t *testing.T) {
	setup(t)
	start := time.Now()
	config.IdleTimeoutSecs = 7
	exitCode := RunWorker()
	end := time.Now()
	if exitCode != IDLE_TIMEOUT {
		t.Fatalf("Was expecting exit code %v, but got exit code %v", IDLE_TIMEOUT, exitCode)
	}
	// Round(0) forces wall time calculation instead of monotonic time in case machine slept etc
	if secsAlive := end.Round(0).Sub(start).Seconds(); secsAlive < 7 {
		t.Fatalf("Worker died early - lasted for %v seconds", secsAlive)
	}
}

// TestIdleTimeoutChecksWorkerManager verifies that when running with
// worker-runner, the worker checks with Worker Manager before shutting down
// due to idle timeout. On the first idle timeout, WM says don't terminate,
// so the idle timer resets. On the second idle timeout, WM says terminate,
// so the worker exits with IDLE_TIMEOUT. This proves the timer was reset.
func TestIdleTimeoutChecksWorkerManager(t *testing.T) {
	if os.Getenv("GW_TESTS_USE_EXTERNAL_TASKCLUSTER") != "" {
		t.Skip("This test requires mock services")
	}

	setup(t)

	// The main loop calls checkWhetherToTerminate() at the top of each
	// iteration (loop-top check) and again when idle timeout fires. With a
	// 5-second wait between iterations and IdleTimeoutSecs=3, the call
	// sequence is:
	//   call 1: loop-top (t≈0s)
	//   call 2: loop-top (t≈5s)
	//   call 3: idle timeout (t≈5s, idle time > 3s) → WM says false, timer resets
	//   call 4: loop-top (t≈10s)
	//   call 5: idle timeout (t≈10s) → WM says true, exits with IDLE_TIMEOUT
	mocktc.ShouldTerminateAfterNCalls = 5
	t.Cleanup(func() { mocktc.ShouldTerminateAfterNCalls = 0 })

	setupWorkerRunnerTest(t, "should-worker-terminate")
	withWorkerRunner = true
	t.Cleanup(func() { withWorkerRunner = false })

	config.IdleTimeoutSecs = 3
	start := time.Now()
	exitCode := RunWorker()
	elapsed := time.Since(start)

	if exitCode != IDLE_TIMEOUT {
		t.Fatalf("Was expecting exit code %v (IDLE_TIMEOUT), but got exit code %v", IDLE_TIMEOUT, exitCode)
	}
	// Worker should have been alive for at least 8 seconds, proving the idle
	// timer was reset at least once (3s timeout + reset + 3s timeout ≈ 10s
	// with the 5s inter-loop wait).
	if elapsed.Seconds() < 8 {
		t.Fatalf("Worker should have been alive for at least 8s (idle timer reset), but was alive for %v", elapsed)
	}
}

// TestIdleTimeoutWithoutShouldWorkerTerminateCapability verifies that when
// worker-runner does not support the should-worker-terminate capability (as
// with static and standalone providers), the worker exits on idle timeout
// without consulting Worker Manager. The mock Worker Manager says to terminate
// on the first call, so consulting it would exit with WORKER_MANAGER_SHUTDOWN
// instead.
func TestIdleTimeoutWithoutShouldWorkerTerminateCapability(t *testing.T) {
	if os.Getenv("GW_TESTS_USE_EXTERNAL_TASKCLUSTER") != "" {
		t.Skip("This test requires mock services")
	}

	setup(t)

	mocktc.ShouldTerminateAfterNCalls = 1
	t.Cleanup(func() { mocktc.ShouldTerminateAfterNCalls = 0 })

	setupWorkerRunnerTest(t)
	withWorkerRunner = true
	t.Cleanup(func() { withWorkerRunner = false })

	config.IdleTimeoutSecs = 3
	exitCode := RunWorker()

	if exitCode != IDLE_TIMEOUT {
		t.Fatalf("Was expecting exit code %v (IDLE_TIMEOUT), but got exit code %v", IDLE_TIMEOUT, exitCode)
	}
}

// TestRevisionNumberStored is useful for ensuring that the test binary
// includes the git revision number, so that it emulates the release binary.
// There is a separate test that the release binary includes the revision
// number in build.sh.
func TestRevisionNumberStored(t *testing.T) {
	if !regexp.MustCompile("^[0-9a-f]{40}$").MatchString(revision) {

		// The version number in this error message is automatically updated on release by infrastructure/tooling/src/release/tasks.js

		t.Fatalf("Git revision could not be determined - got '%v' but expected to match regular expression '^[0-9a-f](40)$'\n"+
			"Did you specify `-ldflags \"-X github.com/taskcluster/taskcluster/v120/workers/generic-worker.revision=<GIT REVISION>\"` in your go test command?\n"+
			"Try building generic-worker using the /workers/generic-worker/build.(sh|cmd) script in the taskcluster monorepo.", revision)
	}
	t.Logf("Git revision successfully retrieved: %v", revision)
}

// TestLogFormat tests the formatting of the various logging methods as
// required by treeherder log parsing.
func TestLogFormat(t *testing.T) {
	type LogFormatTest struct {
		LogCall      func(task *TaskRun)
		ResultFormat string
	}
	testCases := []LogFormatTest{
		{
			LogCall: func(task *TaskRun) {
				task.Info("Another day for you and me in paradise")
			},
			ResultFormat: `^\[taskcluster 20\d{2}-[01]\d-[0123]\dT[012]\d:[012345]\d:[012345]\d\.\d{3}Z\] Another day for you and me in paradise` + "\n$",
		},
		{
			LogCall: func(task *TaskRun) {
				task.Warn("I believe in a thing called love")
			},
			ResultFormat: `^\[taskcluster:warn 20\d{2}-[01]\d-[0123]\dT[012]\d:[012345]\d:[012345]\d\.\d{3}Z\] I believe in a thing called love` + "\n$",
		},
		{
			LogCall: func(task *TaskRun) {
				task.Error("Well lawdy, lawdy, lawdy Miss Clawdy")
			},
			ResultFormat: `^\[taskcluster:error\] Well lawdy, lawdy, lawdy Miss Clawdy` + "\n$",
		},
		{
			LogCall: func(task *TaskRun) {
				task.Infof("It only takes a minute %v", "girl")
			},
			ResultFormat: `^\[taskcluster 20\d{2}-[01]\d-[0123]\dT[012]\d:[012345]\d:[012345]\d\.\d{3}Z\] It only takes a minute girl` + "\n$",
		},
		{
			LogCall: func(task *TaskRun) {
				task.Warnf("When you %v %v best, but you don't succeed", "try", "your")
			},
			ResultFormat: `^\[taskcluster:warn 20\d{2}-[01]\d-[0123]\dT[012]\d:[012345]\d:[012345]\d\.\d{3}Z\] When you try your best, but you don't succeed` + "\n$",
		},
		{
			LogCall: func(task *TaskRun) {
				task.Errorf("Thought I saw a man %v to life", "brought")
			},
			ResultFormat: `^\[taskcluster:error\] Thought I saw a man brought to life` + "\n$",
		},
	}
	for _, test := range testCases {
		logWriter := new(bytes.Buffer)
		task := &TaskRun{
			logWriter: logWriter,
		}
		test.LogCall(task)
		{
			task.logMux.RLock()
			defer task.logMux.RUnlock()
			if !regexp.MustCompile(test.ResultFormat).MatchString(logWriter.String()) {
				t.Fatalf("Expected log line '%v' to match regexp '%v' but it didn't.", logWriter.String(), test.ResultFormat)
			}
		}
	}
}

func TestExecutionErrorsText(t *testing.T) {
	errors := ExecutionErrors{
		&CommandExecutionError{
			Cause:      fmt.Errorf("Oh dear oh dear"),
			Reason:     malformedPayload,
			TaskStatus: failed,
		},
		&CommandExecutionError{
			Cause:      fmt.Errorf("This isn't good"),
			Reason:     workerShutdown,
			TaskStatus: aborted,
		},
	}
	expectedError := "Oh dear oh dear"
	actualError := errors.Error()
	if expectedError != actualError {
		t.Log("Was expecting error:")
		t.Log(expectedError)
		t.Log("but got:")
		t.Log(actualError)
		t.FailNow()
	}
}

func TestExecutionErrorsAdd(t *testing.T) {
	errors := &ExecutionErrors{}
	errors.add(nil)
	if errors.Occurred() {
		t.Fatal("adding nil should be a no-op")
	}
	errors.add(&CommandExecutionError{Cause: fmt.Errorf("first")})
	errors.add(&CommandExecutionError{Cause: fmt.Errorf("second")})
	if got := len(*errors); got != 2 {
		t.Fatalf("expected 2 errors, got %d", got)
	}
	if errors.Error() != "first" {
		t.Fatalf("Error() should report first error, got %q", errors.Error())
	}
}

// If a task tries to execute a file that isn't executable for the current
// user, it should result in a task failure, rather than a task exception,
// since the task is at fault, not the worker.
//
// See https://bugzil.la/1479415
func TestNonExecutableBinaryFailsTask(t *testing.T) {
	setup(t)
	commands := copyTestdataFile("ed25519_public_key")
	commands = append(commands, singleCommandNoArgs(filepath.Join(taskContext.TaskDir, "ed25519_public_key"))...)
	payload := GenericWorkerPayload{
		Command:    commands,
		MaxRunTime: 10,
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)

	_ = submitAndAssert(t, td, payload, "failed", "failed")
}

// TestRemoveTaskDirs creates a temp directory containing files and folders
// whose names begin with 'task_', other files and folders that don't, then
// calls removeTaskDirs(tempDir), and tests that only folders that started with
// 'task_' were deleted and that the other files and folders were not.
func TestRemoveTaskDirs(t *testing.T) {
	d := t.TempDir()
	for _, dir := range []string{
		"task_1234561234", // should remain
		"task_12345",      // should be deleted
		"task_task_test",  // should be deleted
		"test_12345",      // should remain
		"bfdnbdfd",        // should remain
	} {
		err := os.MkdirAll(filepath.Join(d, dir), 0777)
		if err != nil {
			t.Fatalf("Could not create temp %v directory: %v", dir, err)
		}
	}
	for _, file := range []string{
		filepath.Join("task_1234561234", "xyz"), // should remain
		"task_23456",                            // should remain
		"task_best_vest",                        // should remain
		"testt_65536",                           // should remain
		"applesnpears",                          // should remain
		filepath.Join("task_12345", "abcde"),    // should be deleted
	} {
		err := os.WriteFile(filepath.Join(d, file), []byte("hello world"), 0777)
		if err != nil {
			t.Fatalf("Could not write %v file: %v", file, err)
		}
	}
	deleteTaskDirs(d, "task_1234561234")
	fi, err := os.ReadDir(d)
	if err != nil {
		t.Fatalf("Error reading directory listing of %v: %v", d, err)
	}
	expectedDirs := map[string]bool{
		"task_1234561234": true,
		"test_12345":      true,
		"bfdnbdfd":        true,
	}
	expectedFiles := map[string]bool{
		"task_23456":     true,
		"task_best_vest": true,
		"testt_65536":    true,
		"applesnpears":   true,
	}
	if len(fi) != len(expectedDirs)+len(expectedFiles) {
		t.Logf("Found:")
		for _, file := range fi {
			if file.IsDir() {
				t.Logf("  Directory %v", file.Name())
			} else {
				t.Logf("  File %v", file.Name())
			}
		}
		t.Logf("Expected files: %v", expectedFiles)
		t.Logf("Expected directories: %v", expectedDirs)
		t.Fatalf("Expected to find %v directory records (%v dirs + %v files) but found %v", len(expectedDirs)+len(expectedFiles), len(expectedDirs), len(expectedFiles), len(fi))
	}
	for _, file := range fi {
		if file.IsDir() {
			if !expectedDirs[file.Name()] {
				t.Fatalf("Didn't expect to find dir %v but found it under temp dir %v", file.Name(), d)
			}
		} else {
			if !expectedFiles[file.Name()] {
				t.Fatalf("Didn't expect to find file %v but found it under temp dir %v", file.Name(), d)
			}
		}
	}
}

func TestUsage(t *testing.T) {
	usage := usage("generic-worker")
	if !strings.Contains(usage, "Exit Codes:") {
		t.Fatal("Was expecting the usage text to include information about exit codes")
	}
}

type FakeWriter struct {
	written []byte
}

func (w *FakeWriter) Write(p []byte) (n int, err error) {
	w.written = p
	return len(p), nil
}

func TestProtocolStdio(t *testing.T) {
	reader := bytes.NewBufferString(`~{"type":"welcome", "capabilities": ["graceful-termination"]}` + "\n")
	writer := &FakeWriter{}

	initializeWorkerRunnerProtocol(reader, writer, true)
	defer teardownWorkerRunnerProtocol()
	// Capable waits until the protocol is initialized and capabilities are fully determined
	require.True(t, WorkerRunnerProtocol.Capable("graceful-termination"))
}

func TestProtocolNull(t *testing.T) {
	reader := bytes.NewBufferString(`~{"type":"welcome", "capabilities": ["graceful-termination"]}` + "\n")
	writer := &FakeWriter{}

	initializeWorkerRunnerProtocol(reader, writer, false)
	defer teardownWorkerRunnerProtocol()
	// withWorkerRunner is false, so we are using a NullTransport and the capability is not available
	require.False(t, WorkerRunnerProtocol.Capable("graceful-termination"))
}

func TestAbortAfterMaxRunTime(t *testing.T) {
	setup(t)

	// Include a writable directory cache, to test that caches are purged
	// rather than preserved when a task aborts prematurely.
	mounts := []MountEntry{
		// requires scope "generic-worker:cache:tc-test-cache-1"
		&WritableDirectoryCache{
			CacheName: "tc-test-cache-1",
			Directory: filepath.Join("bananas"),
		},
	}

	payload := GenericWorkerPayload{
		Mounts: toMountArray(t, &mounts),
		Command: append(
			logOncePerSecond(33, filepath.Join("bananas", "banana.log")),
			// also make sure subsequent commands after abort don't run
			helloGoodbye()...,
		),
		MaxRunTime: 5,
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)
	td.Scopes = []string{"generic-worker:cache:tc-test-cache-1"}

	taskID := scheduleTask(t, td, payload)
	startTime := time.Now()
	ensureResolution(t, taskID, "failed", "failed")
	endTime := time.Now()
	// check uploaded log mentions abortion
	// note: we do this rather than local log, to check also log got uploaded
	// as failure path requires that task is resolved before logs are uploaded
	bytes := getArtifactContent(t, taskID, "public/logs/live_backing.log")
	logtext := string(bytes)
	if !strings.Contains(logtext, "max run time exceeded") {
		t.Log("Was expecting log file to mention task abortion, but it doesn't:")
		t.Fatal(logtext)
	}
	if strings.Contains(logtext, "hello") {
		t.Log("Task should have been aborted before 'hello' was logged, but log contains 'hello':")
		t.Fatal(logtext)
	}
	if !strings.Contains(logtext, "Purging caches since the task was aborted") {
		t.Log("Was expecting caches of an aborted task to be purged, but log doesn't mention it:")
		t.Fatal(logtext)
	}
	duration := endTime.Sub(startTime).Seconds()
	if duration < 5 {
		t.Fatalf("Task %v should have taken at least 5 seconds, but took %v seconds", taskID, duration)
	}
	if duration > 25 {
		t.Fatalf("Task %v should have taken no more than 25 seconds, but took %v seconds", taskID, duration)
	}
}

// If a task tries to execute a command that doesn't exist, it should result in
// a task failure, rather than a task exception, since the task is at fault,
// not the worker.
//
// See https://bugzil.la/1479415
func TestNonExistentCommandFailsTask(t *testing.T) {
	setup(t)
	payload := GenericWorkerPayload{
		Command:    singleCommandNoArgs(slugid.Nice()),
		MaxRunTime: 10,
	}
	defaults.SetDefaults(&payload)
	td := testTask(t)

	_ = submitAndAssert(t, td, payload, "failed", "failed")
}

// captureSentryReports replaces reportToSentry for the duration of the test,
// and returns a function that returns what was reported.
func captureSentryReports(t *testing.T) func() []string {
	t.Helper()
	var mu sync.Mutex
	var reported []string
	reportToSentry = func(r any) {
		mu.Lock()
		defer mu.Unlock()
		reported = append(reported, fmt.Sprint(r))
	}
	t.Cleanup(func() { reportToSentry = ReportCrashToSentry })
	return func() []string {
		backgroundReports.Wait()
		mu.Lock()
		defer mu.Unlock()
		return append([]string{}, reported...)
	}
}

// testBackingLogContentUploadFailure runs a task whose backing log can't be
// uploaded to S3, and checks that the run resolves as
// exception/worker-shutdown (so the Queue retries it), the failure is
// reported to Sentry, and the worker exits with INTERNAL_ERROR.
func testBackingLogContentUploadFailure(t *testing.T, payload GenericWorkerPayload) {
	t.Helper()
	if os.Getenv("GW_TESTS_USE_EXTERNAL_TASKCLUSTER") != "" {
		t.Skip("This test requires mock services")
	}
	setup(t)
	sentryReports := captureSentryReports(t)

	payload.MaxRunTime = 10
	defaults.SetDefaults(&payload)
	// mock S3 rejects uploads of objects whose name contains fail-with-403
	payload.Logs.Backing = "public/logs/fail-with-403.log"
	td := testTask(t)
	taskID := scheduleTask(t, td, payload)

	execute(t, INTERNAL_ERROR)

	queue := serviceFactory.Queue(config.Credentials(), config.RootURL)
	status, err := queue.Status(taskID)
	require.NoError(t, err)
	run := status.Status.Runs[0]
	require.Equal(t, "exception/worker-shutdown", run.State+"/"+run.ReasonResolved)

	reported := sentryReports()
	require.Len(t, reported, 1)
	require.Contains(t, reported[0], "could not upload reserved artifact public/logs/fail-with-403.log")
}

// A backing log upload failure should resolve the run as an exception that
// the Queue retries, even if the task had already failed.
func TestBackingLogContentUploadFailureAfterTaskFailure(t *testing.T) {
	testBackingLogContentUploadFailure(t, GenericWorkerPayload{Command: returnExitCode(1)})
}

func TestBackingLogContentUploadFailureAfterTaskSuccess(t *testing.T) {
	testBackingLogContentUploadFailure(t, GenericWorkerPayload{Command: returnExitCode(0)})
}

// When the worker can't upload content, a task artifact usually fails to
// upload before the backing log does, so is the first error.
func TestBackingLogContentUploadFailureAfterTaskArtifactFailure(t *testing.T) {
	testBackingLogContentUploadFailure(t, GenericWorkerPayload{
		Command: copyTestdataFile("SampleArtifacts/_/X.txt"),
		Artifacts: []Artifact{
			{
				Path: "SampleArtifacts/_/X.txt",
				Type: "file",
				Name: "public/fail-with-403/X.txt",
			},
		},
	})
}
