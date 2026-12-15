package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestGeneratedOneOfMountAndContentRoundTrip(t *testing.T) {
	rawPayload := `{
		"maxRunTime": 60,
		"mounts": [
			{
				"file": "a.txt",
				"content": {"raw": "hello"}
			},
			{
				"file": "b.txt",
				"content": {"base64": "aGk="}
			},
			{
				"directory": "ro",
				"format": "zip",
				"content": {"url": "https://example.com/a.zip", "sha256": "abc"}
			},
			{
				"directory": "cache",
				"cacheName": "my-cache",
				"format": "zip",
				"content": {"taskId": "AAAAAAAAAAAAAAAAAAAAAA", "artifact": "public/a.zip"}
			},
			{
				"directory": "empty-cache",
				"cacheName": "empty"
			},
			{
				"file": "idx.txt",
				"content": {"namespace": "some.ns", "artifact": "public/idx.txt"}
			}
		]
	}`

	var got GenericWorkerPayload
	if err := json.Unmarshal([]byte(rawPayload), &got); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}

	if len(got.Mounts) != 6 {
		t.Fatalf("expected 6 mounts, got %d", len(got.Mounts))
	}

	fm0, ok := got.Mounts[0].(*FileMount)
	if !ok {
		t.Fatalf("mount 0: expected *FileMount, got %T", got.Mounts[0])
	}
	if rc, ok := fm0.Content.(*RawContent); !ok || rc.Raw != "hello" {
		t.Fatalf("mount 0 content: expected *RawContent{Raw: hello}, got %#v", fm0.Content)
	}

	fm1, ok := got.Mounts[1].(*FileMount)
	if !ok {
		t.Fatalf("mount 1: expected *FileMount, got %T", got.Mounts[1])
	}
	if bc, ok := fm1.Content.(*Base64Content); !ok || bc.Base64 != "aGk=" {
		t.Fatalf("mount 1 content: expected *Base64Content, got %#v", fm1.Content)
	}

	rod, ok := got.Mounts[2].(*ReadOnlyDirectory)
	if !ok {
		t.Fatalf("mount 2: expected *ReadOnlyDirectory, got %T", got.Mounts[2])
	}
	if uc, ok := rod.Content.(*URLContent); !ok || uc.URL != "https://example.com/a.zip" {
		t.Fatalf("mount 2 content: expected *URLContent, got %#v", rod.Content)
	}

	// WritableDirectoryCache with content + format overlaps ReadOnlyDirectory's
	// required keys, so additionalProperties:false disambiguates it without
	// depending on variant ordering.
	wdc, ok := got.Mounts[3].(*WritableDirectoryCache)
	if !ok || wdc.CacheName != "my-cache" {
		t.Fatalf("mount 3: expected *WritableDirectoryCache, got %#v", got.Mounts[3])
	}
	if ac, ok := wdc.Content.(*ArtifactContent); !ok || ac.Artifact != "public/a.zip" {
		t.Fatalf("mount 3 content: expected *ArtifactContent, got %#v", wdc.Content)
	}

	wdcEmpty, ok := got.Mounts[4].(*WritableDirectoryCache)
	if !ok || wdcEmpty.Content != nil {
		t.Fatalf("mount 4: expected *WritableDirectoryCache with nil content, got %#v", got.Mounts[4])
	}

	fm5, ok := got.Mounts[5].(*FileMount)
	if !ok {
		t.Fatalf("mount 5: expected *FileMount, got %T", got.Mounts[5])
	}
	if ic, ok := fm5.Content.(*IndexedContent); !ok || ic.Namespace != "some.ns" {
		t.Fatalf("mount 5 content: expected *IndexedContent, got %#v", fm5.Content)
	}

	// Marshal back to JSON and unmarshal again to verify round-trip fidelity.
	remarshaled, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	var roundTripped GenericWorkerPayload
	if err := json.Unmarshal(remarshaled, &roundTripped); err != nil {
		t.Fatalf("round-trip json.Unmarshal failed: %v", err)
	}
	if !reflect.DeepEqual(got, roundTripped) {
		t.Fatalf("round-trip mismatch:\ngot:  %#v\nwant: %#v", roundTripped, got)
	}
}

func TestGeneratedOneOfRejectsInvalidMountOrContent(t *testing.T) {
	if _, err := UnmarshalMount([]byte(`{"unknown": true}`)); err == nil {
		t.Fatal("expected error for unknown mount object")
	}
	if _, err := UnmarshalContent([]byte(`{"unknown": true}`)); err == nil {
		t.Fatal("expected error for unknown content object")
	}
	if _, err := UnmarshalContent([]byte(`"not-an-object"`)); err == nil {
		t.Fatal("expected error for non-object content")
	}
}
