package host

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBootTime(t *testing.T) {
	bootTime, err := BootTime()
	if err != nil {
		t.Fatal(err)
	}
	if bootTime.IsZero() || bootTime.After(time.Now()) {
		t.Fatalf("implausible boot time %v", bootTime)
	}
}

func TestRelativeProgramRefused(t *testing.T) {
	ok := successfulCommand()
	for _, name := range []string{filepath.Base(ok[0]), filepath.Join("bin", filepath.Base(ok[0]))} {
		if err := Run(name, ok[1:]...); err == nil {
			t.Errorf("Run(%q) didn't refuse a non-absolute program", name)
		}
		if _, err := CombinedOutput(name, ok[1:]...); err == nil {
			t.Errorf("CombinedOutput(%q) didn't refuse a non-absolute program", name)
		}
		if _, err := Output(name, ok[1:]...); err == nil {
			t.Errorf("Output(%q) didn't refuse a non-absolute program", name)
		}
	}
}

func TestRunReturnsErrorOnFailure(t *testing.T) {
	cmd := failingCommand()
	if err := Run(cmd[0], cmd[1:]...); err == nil {
		t.Fatal("Run didn't return an error despite the command failing")
	}
}

func TestCombinedOutputReturnsErrorAndOutput(t *testing.T) {
	cmd := failingCommand()
	out, err := CombinedOutput(cmd[0], cmd[1:]...)
	if err == nil {
		t.Fatal("CombinedOutput didn't return an error despite the command failing")
	}
	if !strings.Contains(out, "kaboom") {
		t.Fatalf("CombinedOutput did not return command output, got %q", out)
	}
}

func TestRunBatchReturnsErrorWhenFailNotAllowed(t *testing.T) {
	if err := RunBatch(false, failingCommand(), successfulCommand()); err == nil {
		t.Fatal("RunBatch did not return an error for a failing command")
	}
}

func TestRunIgnoreError(t *testing.T) {
	cmd := failingCommand()

	found, err := RunIgnoreError("kaboom", cmd[0], cmd[1:]...)
	if err != nil {
		t.Fatalf("RunIgnoreError returned an error despite the expected output being there: %v", err)
	}
	if !found {
		t.Fatal("RunIgnoreError did not report the expected output as found")
	}

	found, err = RunIgnoreError("not in output", cmd[0], cmd[1:]...)
	if err == nil {
		t.Fatal("RunIgnoreError did not return an error for an unexpected command failure")
	}
	if found {
		t.Fatal("RunIgnoreError reported output as found. It was not")
	}

	ok := successfulCommand()
	found, err = RunIgnoreError("kaboom", ok[0], ok[1:]...)
	if err != nil {
		t.Fatalf("RunIgnoreError returned an error for a successful command: %v", err)
	}
	if found {
		t.Fatal("RunIgnoreError reported output found for a successful command")
	}
}
