package jsonschema2go

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xeipuuv/gojsonschema"
)

type oneOfCase struct {
	name     string
	branches []string // branch schemas, each with a "title"
	inputs   []string
}

var provablyDisjointOneOfCases = []oneOfCase{
	{
		// Required discriminator with single-value enum.
		name: "RequiredSingleValueEnum",
		branches: []string{
			`{"title":"Dog","type":"object","additionalProperties":false,"required":["type","name"],
			  "properties":{"type":{"type":"string","enum":["dog"]},"name":{"type":"string"}}}`,
			`{"title":"Cat","type":"object","additionalProperties":false,"required":["type","name"],
			  "properties":{"type":{"type":"string","enum":["cat"]},"name":{"type":"string"}}}`,
		},
		inputs: []string{`{"type":"dog","name":"fred"}`, `{"type":"cat","name":"sarah"}`},
	},
	{
		// Required discriminator with disjoint multi-value string enums.
		name: "MultiValueEnumDiscriminator",
		branches: []string{
			`{"title":"Canine","type":"object","additionalProperties":false,"required":["type","name"],
			  "properties":{"type":{"enum":["dog","wolf"]},"name":{"type":"string"}}}`,
			`{"title":"Feline","type":"object","additionalProperties":false,"required":["type","name"],
			  "properties":{"type":{"enum":["cat","lion"]},"name":{"type":"string"}}}`,
		},
		inputs: []string{`{"type":"wolf","name":"fred"}`, `{"type":"lion","name":"sarah"}`},
	},
	{
		// Same required key, disjoint JSON value kinds (string vs integer).
		name: "PropertyTypeDiscriminator",
		branches: []string{
			`{"title":"Named","type":"object","additionalProperties":false,"required":["id"],
			  "properties":{"id":{"type":"string"}}}`,
			`{"title":"Numbered","type":"object","additionalProperties":false,"required":["id"],
			  "properties":{"id":{"type":"integer"}}}`,
		},
		inputs: []string{`{"id":"fred"}`, `{"id":42}`},
	},
	{
		// Required key in one branch forbidden by additionalProperties:false in the other.
		name: "RequiredVsForbiddenKey",
		branches: []string{
			`{"title":"Dog","type":"object","additionalProperties":false,"required":["name","bark"],
			  "properties":{"name":{"type":"string"},"bark":{"type":"string"}}}`,
			`{"title":"Cat","type":"object","additionalProperties":false,"required":["name"],
			  "properties":{"name":{"type":"string"},"meow":{"type":"string"}}}`,
		},
		inputs: []string{`{"name":"fred","bark":"woof"}`, `{"name":"sarah","meow":"purr"}`, `{"name":"mittens"}`},
	},
}

func TestOneOfDispatchMatchesJSONSchemaSemantics(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}
	for _, tc := range provablyDisjointOneOfCases {
		t.Run(tc.name, func(t *testing.T) {
			// Ground truth from a real validator.
			want := make([]string, len(tc.inputs))
			for i, in := range tc.inputs {
				var matches []string
				for _, br := range tc.branches {
					res, err := gojsonschema.Validate(gojsonschema.NewStringLoader(br), gojsonschema.NewStringLoader(in))
					if err != nil {
						t.Fatalf("validate: %v", err)
					}
					if res.Valid() {
						var b struct{ Title string }
						_ = json.Unmarshal([]byte(br), &b)
						matches = append(matches, "*example."+b.Title)
					}
				}
				if len(matches) != 1 {
					t.Fatalf("test bug: input %s valid against %d branches, oneOf needs exactly 1", in, len(matches))
				}
				want[i] = matches[0]
			}

			got := runGeneratedDispatcher(t, tc)
			for i, in := range tc.inputs {
				if got[i] != want[i] {
					t.Errorf("input %s: JSON Schema says %s, generated dispatcher returned %s", in, want[i], got[i])
				}
			}
		})
	}
}

func TestOneOfRejectsUnprovableOrUnsupportedSchemasAtGenerationTime(t *testing.T) {
	cases := []struct {
		name           string
		branches       []string
		wantErrContain []string
	}{
		{
			// Optional properties only: {"name":"fred"} satisfies both branches.
			name: "OptionalPropertiesWithNoAdditional",
			branches: []string{
				`{"title":"Dog","type":"object","additionalProperties":false,"required":["name"],
				  "properties":{"name":{"type":"string"},"bark":{"type":"string"}}}`,
				`{"title":"Cat","type":"object","additionalProperties":false,"required":["name"],
				  "properties":{"name":{"type":"string"},"meow":{"type":"string"}}}`,
			},
			wantErrContain: []string{"Pet", "Dog", "Cat"},
		},
		{
			// Discriminator const is optional (not listed in required).
			name: "OptionalConstDiscriminator",
			branches: []string{
				`{"title":"Dog","type":"object","additionalProperties":false,"required":["name"],
				  "properties":{"type":{"const":"dog"},"name":{"type":"string"}}}`,
				`{"title":"Cat","type":"object","additionalProperties":false,"required":["name"],
				  "properties":{"type":{"const":"cat"},"name":{"type":"string"}}}`,
			},
			wantErrContain: []string{"Pet", "Dog", "Cat"},
		},
		{
			// Nested discriminator one level down cannot be separated at top level.
			name: "NestedDiscriminator",
			branches: []string{
				`{"title":"DogOwner","type":"object","additionalProperties":false,"required":["pet"],
				  "properties":{"pet":{"type":"object","required":["type"],"properties":{"type":{"const":"dog"}}}}}`,
				`{"title":"CatOwner","type":"object","additionalProperties":false,"required":["pet"],
				  "properties":{"pet":{"type":"object","required":["type"],"properties":{"type":{"const":"cat"}}}}}`,
			},
			wantErrContain: []string{"Pet", "DogOwner", "CatOwner"},
		},
		{
			// patternProperties makes the closed allowed-keys check unsound.
			name: "PatternPropertiesWrongVariant",
			branches: []string{
				`{"title":"Plugin","type":"object","additionalProperties":false,"required":["name"],
				  "properties":{"name":{"type":"string"}},
				  "patternProperties":{"^x-":{"type":"string","minLength":5}}}`,
				`{"title":"Builtin","type":"object","additionalProperties":false,"required":["name"],
				  "properties":{"name":{"type":"string"},"x-mode":{"enum":["fast","slow"]}}}`,
			},
			wantErrContain: []string{"Pet", "Plugin", "patternProperties"},
		},
		{
			// Overlapping multi-value string enums are not disjoint.
			name: "OverlappingMultiValueEnum",
			branches: []string{
				`{"title":"Canine","type":"object","additionalProperties":false,"required":["type"],
				  "properties":{"type":{"enum":["dog","fox"]}}}`,
				`{"title":"Wild","type":"object","additionalProperties":false,"required":["type"],
				  "properties":{"type":{"enum":["fox","bear"]}}}`,
			},
			wantErrContain: []string{"Pet", "Canine", "Wild"},
		},
		{
			// integer and number share the JSON number kind and are not disjoint.
			name: "IntegerVsNumberPropertyTypeNotDisjoint",
			branches: []string{
				`{"title":"IntVal","type":"object","additionalProperties":false,"required":["id"],
				  "properties":{"id":{"type":"integer"}}}`,
				`{"title":"NumVal","type":"object","additionalProperties":false,"required":["id"],
				  "properties":{"id":{"type":"number"}}}`,
			},
			wantErrContain: []string{"Pet", "IntVal", "NumVal"},
		},
		{
			// Open additionalProperties means neither branch forbids the other's required key.
			name: "OpenAdditionalPropertiesNotDisjoint",
			branches: []string{
				`{"title":"Alpha","type":"object","required":["a"],
				  "properties":{"a":{"type":"string"}}}`,
				`{"title":"Beta","type":"object","required":["b"],
				  "properties":{"b":{"type":"string"}}}`,
			},
			wantErrContain: []string{"Pet", "Alpha", "Beta"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			schema := fmt.Sprintf(`{
  "$schema": "http://json-schema.org/draft-06/schema#",
  "title": "Holder",
  "type": "object",
  "additionalProperties": false,
  "required": ["pet"],
  "properties": {"pet": {"title": "Pet", "oneOf": [%s]}}
}`, strings.Join(tc.branches, ","))
			schemaPath := filepath.Join(dir, "schema.json")
			if err := os.WriteFile(schemaPath, []byte(schema), 0o600); err != nil {
				t.Fatal(err)
			}
			job := Job{
				Package:              "example",
				ExportTypes:          true,
				URLs:                 []string{"file://" + schemaPath},
				DisableNestedStructs: true,
				EnableOneOf:          true,
			}
			_, err := job.Execute()
			if err == nil {
				t.Fatalf("expected Job.Execute() to fail for %s, but it succeeded", tc.name)
			}
			for _, sub := range tc.wantErrContain {
				if !strings.Contains(err.Error(), sub) {
					t.Errorf("error %q missing expected substring %q", err.Error(), sub)
				}
			}
		})
	}
}

// runGeneratedDispatcher generates Go types for a oneOf of tc.branches,
// compiles them with a small driver, and returns, per input, the dynamic type
// returned by UnmarshalPet (or the error).
func runGeneratedDispatcher(t *testing.T, tc oneOfCase) []string {
	t.Helper()
	dir := t.TempDir()
	schema := fmt.Sprintf(`{
  "$schema": "http://json-schema.org/draft-06/schema#",
  "title": "Holder",
  "type": "object",
  "additionalProperties": false,
  "required": ["pet"],
  "properties": {"pet": {"title": "Pet", "oneOf": [%s]}}
}`, strings.Join(tc.branches, ","))
	schemaPath := filepath.Join(dir, "schema.json")
	if err := os.WriteFile(schemaPath, []byte(schema), 0o600); err != nil {
		t.Fatal(err)
	}
	job := Job{
		Package:              "example",
		ExportTypes:          true,
		URLs:                 []string{"file://" + schemaPath},
		DisableNestedStructs: true,
		EnableOneOf:          true,
	}
	res, err := job.Execute()
	if err != nil {
		t.Fatalf("Job.Execute: %v", err)
	}
	src := string(res.SourceCode)
	if !strings.Contains(src, "func UnmarshalPet(") {
		t.Fatalf("no oneOf dispatcher generated:\n%s", src)
	}
	pkgDir := filepath.Join(dir, "mod", "example")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	inputs, _ := json.Marshal(tc.inputs)
	files := map[string]string{
		filepath.Join(dir, "mod", "go.mod"):   "module m\n\ngo 1.21\n",
		filepath.Join(pkgDir, "generated.go"): src,
		filepath.Join(dir, "mod", "main.go"): fmt.Sprintf(`package main

import (
	"encoding/json"
	"fmt"

	"m/example"
)

func main() {
	var inputs []string
	_ = json.Unmarshal([]byte(%q), &inputs)
	for _, in := range inputs {
		v, err := example.UnmarshalPet([]byte(in))
		if err != nil {
			fmt.Printf("error: %%v\n", err)
			continue
		}
		fmt.Printf("%%T\n", v)
	}
}
`, inputs),
	}
	for p, c := range files {
		if err := os.WriteFile(p, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = filepath.Join(dir, "mod")
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go run: %v\n%s\n--- generated ---\n%s", err, out, src)
	}
	return strings.Split(strings.TrimRight(string(out), "\n"), "\n")
}
