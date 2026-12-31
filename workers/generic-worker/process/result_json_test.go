package process

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestResultJSONPreservesSystemErrorText(t *testing.T) {
	for _, msg := range []string{"launch agent failed: boom", ""} {
		original := Result{SystemError: errors.New(msg), ExitCode: -2, Pid: 123}
		data, err := json.Marshal(original)
		if err != nil {
			t.Fatalf("marshalling Result: %v", err)
		}
		encoded := string(data)
		if !strings.Contains(encoded, `"SystemError":null`) {
			t.Fatalf("new wire must keep SystemError null for old clients, got %s", encoded)
		}
		if !strings.Contains(encoded, `"SystemErrorMessage"`) {
			t.Fatalf("new wire must include SystemErrorMessage, got %s", encoded)
		}

		var decoded Result
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshalling Result: %v", err)
		}
		if decoded.SystemError == nil {
			t.Fatalf("SystemError must stay non-nil for message %q", msg)
		}
		if decoded.SystemError.Error() != msg {
			t.Fatalf("error text = %q, want %q", decoded.SystemError.Error(), msg)
		}
		if decoded.ExitCode != -2 || decoded.Pid != 123 {
			t.Fatalf("other Result fields lost: %#v", decoded)
		}
	}
}

func TestResultJSONNewWireDecodesInOldClient(t *testing.T) {
	data, err := json.Marshal(Result{SystemError: errors.New("boom"), ExitCode: -2})
	if err != nil {
		t.Fatalf("marshalling Result: %v", err)
	}
	// Old clients declared SystemError as `error`; Go only accepts JSON null
	// for a non-empty interface field.
	var old struct {
		SystemError error
		ExitCode    int
	}
	if err := json.Unmarshal(data, &old); err != nil {
		t.Fatalf("old client failed to decode new wire JSON %s: %v", data, err)
	}
	if old.SystemError != nil {
		t.Fatalf("old client got SystemError %v, want nil from null wire field", old.SystemError)
	}
	if old.ExitCode != -2 {
		t.Fatalf("old client ExitCode = %d, want -2", old.ExitCode)
	}
}

func TestResultJSONDecodesLegacyDaemonValues(t *testing.T) {
	t.Run("legacy object", func(t *testing.T) {
		data := []byte(`{"SystemError":{"Op":"open","Path":"/tmp/x"},"ExitCode":-2,"Pid":0}`)
		var decoded Result
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("new worker must decode legacy object SystemError, got %v", err)
		}
		if decoded.SystemError == nil {
			t.Fatal("legacy object SystemError must become non-nil error")
		}
		if !strings.Contains(decoded.SystemError.Error(), `"Op":"open"`) {
			t.Fatalf("raw legacy error payload not preserved: %q", decoded.SystemError.Error())
		}
		if decoded.ExitCode != -2 {
			t.Fatalf("ExitCode = %d, want -2", decoded.ExitCode)
		}
	})
	t.Run("legacy string", func(t *testing.T) {
		var decoded Result
		if err := json.Unmarshal([]byte(`{"SystemError":"old text"}`), &decoded); err != nil {
			t.Fatalf("new worker must decode legacy string SystemError, got %v", err)
		}
		if decoded.SystemError == nil || decoded.SystemError.Error() != "old text" {
			t.Fatalf("SystemError = %v, want old text", decoded.SystemError)
		}
	})
	t.Run("legacy null", func(t *testing.T) {
		var decoded Result
		if err := json.Unmarshal([]byte(`{"SystemError":null,"ExitCode":0}`), &decoded); err != nil {
			t.Fatalf("unmarshalling null SystemError: %v", err)
		}
		if decoded.SystemError != nil {
			t.Fatalf("SystemError = %v, want nil", decoded.SystemError)
		}
	})
}
