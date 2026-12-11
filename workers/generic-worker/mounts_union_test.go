package main

import (
	"encoding/json"
	"testing"
)

// TestPayloadContentFrom verifies that mount content discrimination uses
// the generic jsonunion decoder and picks the concrete content type based
// on its distinguishing typed field.
func TestPayloadContentFrom(t *testing.T) {
	testCases := []struct {
		name string
		raw  string
		want string // expected concrete type description
	}{
		{"artifact", `{"taskId": "someTaskId", "artifact": "public/build.tar.gz"}`, "artifact"},
		{"indexed", `{"namespace": "some.namespace", "artifact": "public/build.tar.gz"}`, "indexed"},
		{"url", `{"url": "https://example.com/file.tar.gz"}`, "url"},
		{"raw", `{"raw": "hello"}`, "raw"},
		{"base64", `{"base64": "aGVsbG8="}`, "base64"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			content, err := PayloadContentFrom(json.RawMessage(tc.raw))
			if err != nil {
				t.Fatalf("PayloadContentFrom(%s) returned error: %v", tc.raw, err)
			}
			var got string
			switch c := content.(type) {
			case *ArtifactContent:
				got = "artifact"
				if c.TaskID != "someTaskId" {
					t.Errorf("ArtifactContent.TaskID = %q, want someTaskId", c.TaskID)
				}
			case *IndexedContent:
				got = "indexed"
				if c.Namespace != "some.namespace" {
					t.Errorf("IndexedContent.Namespace = %q, want some.namespace", c.Namespace)
				}
			case *URLContent:
				got = "url"
			case *RawContent:
				got = "raw"
				if c.Raw != "hello" {
					t.Errorf("RawContent.Raw = %q, want hello", c.Raw)
				}
			case *Base64Content:
				got = "base64"
			default:
				t.Fatalf("PayloadContentFrom(%s) returned unexpected type %T", tc.raw, content)
			}
			if got != tc.want {
				t.Errorf("PayloadContentFrom(%s) decoded as %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestPayloadContentFromUnrecognised(t *testing.T) {
	for _, raw := range []string{`{"unknown": "field"}`, `{}`, `"a string"`, `123`} {
		if _, err := PayloadContentFrom(json.RawMessage(raw)); err == nil {
			t.Errorf("PayloadContentFrom(%s) succeeded, want error", raw)
		}
	}
}

// TestMountEntryFrom verifies mount entry discrimination via the generic
// jsonunion decoder: cache mounts are distinguished by cacheName, read-only
// directories by directory, and file mounts by file.
func TestMountEntryFrom(t *testing.T) {
	testCases := []struct {
		name string
		raw  string
		want string // expected concrete type description
	}{
		{"writable cache", `{"cacheName": "my-cache", "directory": "cache"}`, "writable"},
		{"read only directory", `{"directory": "ro", "content": {"raw": "data"}, "format": "tar"}`, "readonly"},
		{"file mount", `{"file": "some/file.txt", "content": {"raw": "data"}}`, "file"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mount, err := mountEntryFrom(json.RawMessage(tc.raw))
			if err != nil {
				t.Fatalf("mountEntryFrom(%s) returned error: %v", tc.raw, err)
			}
			var got string
			switch m := mount.(type) {
			case *WritableDirectoryCache:
				got = "writable"
				if m.CacheName != "my-cache" {
					t.Errorf("WritableDirectoryCache.CacheName = %q, want my-cache", m.CacheName)
				}
			case *ReadOnlyDirectory:
				got = "readonly"
			case *FileMount:
				got = "file"
				if m.File != "some/file.txt" {
					t.Errorf("FileMount.File = %q, want some/file.txt", m.File)
				}
			default:
				t.Fatalf("mountEntryFrom(%s) returned unexpected type %T", tc.raw, mount)
			}
			if got != tc.want {
				t.Errorf("mountEntryFrom(%s) decoded as %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestMountEntryFromUnrecognised(t *testing.T) {
	for _, raw := range []string{`{"unknown": "field"}`, `{}`, `"a string"`} {
		if _, err := mountEntryFrom(json.RawMessage(raw)); err == nil {
			t.Errorf("mountEntryFrom(%s) succeeded, want error", raw)
		}
	}
}
