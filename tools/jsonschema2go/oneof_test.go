package jsonschema2go

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnableOneOfGeneratesInterfacesAndUnmarshalers(t *testing.T) {
	schema := `{
  "$schema": "http://json-schema.org/draft-06/schema#",
  "title": "Container",
  "type": "object",
  "additionalProperties": false,
  "required": ["item", "entries"],
  "properties": {
    "item": {
      "title": "Item",
      "oneOf": [
        {
          "title": "StringItem",
          "type": "string"
        },
        {
          "title": "AlphaItem",
          "type": "object",
          "additionalProperties": false,
          "required": ["type", "alpha"],
          "properties": {
            "type": {"type": "string", "enum": ["alpha"]},
            "alpha": {"type": "string"}
          }
        },
        {
          "title": "BetaItem",
          "type": "object",
          "additionalProperties": false,
          "required": ["type", "beta"],
          "properties": {
            "type": {"type": "string", "enum": ["beta"]},
            "beta": {"type": "string"}
          }
        }
      ]
    },
    "entries": {
      "type": "array",
      "items": {"$ref": "#/definitions/entry"}
    }
  },
  "definitions": {
    "entry": {
      "title": "Entry",
      "oneOf": [
        {
          "title": "BaseEntry",
          "type": "object",
          "additionalProperties": false,
          "required": ["dir", "content"],
          "properties": {
            "dir": {"type": "string"},
            "content": {"type": "string"}
          }
        },
        {
          "title": "CachedEntry",
          "type": "object",
          "additionalProperties": false,
          "required": ["dir", "cacheName"],
          "properties": {
            "dir": {"type": "string"},
            "cacheName": {"type": "string"},
            "content": {"type": "string"}
          }
        }
      ]
    }
  }
}`
	schemaPath := filepath.Join(t.TempDir(), "schema.json")
	if err := os.WriteFile(schemaPath, []byte(schema), 0o600); err != nil {
		t.Fatalf("write schema: %v", err)
	}

	// Default (EnableOneOf=false) keeps json.RawMessage for backwards compatibility.
	defaultJob := Job{
		Package:              "example",
		ExportTypes:          true,
		URLs:                 []string{"file://" + schemaPath},
		DisableNestedStructs: true,
	}
	defaultRes, err := defaultJob.Execute()
	if err != nil {
		t.Fatalf("default Job.Execute() failed: %v", err)
	}
	defaultSrc := string(defaultRes.SourceCode)
	if !strings.Contains(defaultSrc, "Item json.RawMessage") {
		t.Fatalf("expected json.RawMessage when EnableOneOf is false, got:\n%s", defaultSrc)
	}

	// EnableOneOf=true generates sealed interfaces and Unmarshal functions.
	oneOfJob := Job{
		Package:              "example",
		ExportTypes:          true,
		URLs:                 []string{"file://" + schemaPath},
		DisableNestedStructs: true,
		EnableOneOf:          true,
	}
	oneOfRes, err := oneOfJob.Execute()
	if err != nil {
		t.Fatalf("EnableOneOf Job.Execute() failed: %v", err)
	}
	src := string(oneOfRes.SourceCode)
	for _, want := range []string{
		"Item interface {",
		"isItem()",
		"Entry interface {",
		"isEntry()",
		"Item Item `json:\"item\"`",
		"Entries []Entry `json:\"entries\"`",
		"func (StringItem) isItem() {}",
		"func (*AlphaItem) isItem() {}",
		"func (*BetaItem) isItem() {}",
		"func UnmarshalItem(data []byte) (Item, error)",
		"func UnmarshalEntry(data []byte) (Entry, error)",
		"func (x *Container) UnmarshalJSON(data []byte) error",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated source missing %q:\n%s", want, src)
		}
	}
}
