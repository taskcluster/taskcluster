package jsonschema2go

import (
	"fmt"
	"sort"
	"strings"
)

// isOneOfUnion reports whether s resolves to a oneOf schema whose variants can
// be generated as a Go interface with deterministic JSON unmarshaling.
func isOneOfUnion(s *JsonSubSchema) bool {
	if s == nil {
		return false
	}
	t := s.TargetSchema()
	if t == nil || t.OneOf == nil || len(t.OneOf.Items) == 0 {
		return false
	}
	seenKind := make(map[string]bool)
	for _, item := range t.OneOf.Items {
		b := item.TargetSchema()
		if b == nil || b.Type == nil {
			return false
		}
		switch *b.Type {
		case "object":
			if b.Properties == nil || b.OneOf != nil || b.AnyOf != nil || b.AllOf != nil {
				return false
			}
		case "string", "boolean":
			if seenKind[*b.Type] {
				return false
			}
			seenKind[*b.Type] = true
		case "integer", "number":
			if seenKind["number"] {
				return false
			}
			seenKind["number"] = true
		default:
			return false
		}
	}
	return true
}

func isGeneratedStruct(s *JsonSubSchema) bool {
	if s == nil || isOneOfUnion(s) || s.AnyOf != nil || s.AllOf != nil || s.OneOf != nil {
		return false
	}
	if s.Type == nil || *s.Type != "object" || s.Properties == nil {
		return false
	}
	ap := s.AdditionalProperties
	return ap != nil && ap.Boolean != nil && !*ap.Boolean
}

type oneOfField struct {
	MemberName    string
	JSONName      string
	UnionTypeName string
	Kind          string // "direct", "slice", "map"
}

func oneOfFieldsForStruct(s *JsonSubSchema) []oneOfField {
	if !isGeneratedStruct(s) {
		return nil
	}
	var fields []oneOfField
	for _, propName := range s.Properties.SortedPropertyNames {
		prop := s.Properties.Properties[propName]
		target := prop.TargetSchema()
		member := s.Properties.MemberNames[propName]
		if isOneOfUnion(target) {
			fields = append(fields, oneOfField{
				MemberName:    member,
				JSONName:      propName,
				UnionTypeName: target.getTypeName(),
				Kind:          "direct",
			})
			continue
		}
		if target.Type != nil && *target.Type == "array" && target.Items != nil && isOneOfUnion(target.Items) {
			fields = append(fields, oneOfField{
				MemberName:    member,
				JSONName:      propName,
				UnionTypeName: target.Items.TargetSchema().getTypeName(),
				Kind:          "slice",
			})
			continue
		}
		if target.Type != nil && *target.Type == "object" && target.AdditionalProperties != nil &&
			target.AdditionalProperties.Properties != nil && target.Properties == nil &&
			isOneOfUnion(target.AdditionalProperties.Properties) {
			fields = append(fields, oneOfField{
				MemberName:    member,
				JSONName:      propName,
				UnionTypeName: target.AdditionalProperties.Properties.TargetSchema().getTypeName(),
				Kind:          "map",
			})
		}
	}
	return fields
}

// singleStringConst returns the required constant string value if prop defines
// a string const or a single-element string enum.
func singleStringConst(prop *JsonSubSchema) (string, bool) {
	t := prop.TargetSchema()
	if t == nil {
		return "", false
	}
	if t.Const != nil {
		if s, ok := (*t.Const).(string); ok {
			return s, true
		}
	}
	if len(t.Enum) == 1 {
		if s, ok := t.Enum[0].(string); ok {
			return s, true
		}
	}
	return "", false
}

func formatStringSliceLiteral(ss []string) string {
	if len(ss) == 0 {
		return "nil"
	}
	quoted := make([]string, len(ss))
	for i, s := range ss {
		quoted[i] = fmt.Sprintf("%q", s)
	}
	return "[]string{" + strings.Join(quoted, ", ") + "}"
}

func oneOfImplementors(schemaSet *SchemaSet, extraPackages StringSet) string {
	var unions []*JsonSubSchema
	var structsWithOneOf []*JsonSubSchema

	for _, s := range schemaSet.used {
		if isOneOfUnion(s) {
			unions = append(unions, s)
		} else if len(oneOfFieldsForStruct(s)) > 0 {
			structsWithOneOf = append(structsWithOneOf, s)
		}
	}

	if len(unions) == 0 && len(structsWithOneOf) == 0 {
		return ""
	}

	sort.Slice(unions, func(i, j int) bool {
		return unions[i].TypeName < unions[j].TypeName
	})
	sort.Slice(structsWithOneOf, func(i, j int) bool {
		return structsWithOneOf[i].TypeName < structsWithOneOf[j].TypeName
	})

	extraPackages["\"bytes\""] = true
	extraPackages["\"encoding/json\""] = true
	extraPackages["\"errors\""] = true
	extraPackages["\"fmt\""] = true

	var b strings.Builder
	needsObjectHelper := false
	for _, u := range unions {
		for _, item := range u.OneOf.Items {
			if *item.TargetSchema().Type == "object" {
				needsObjectHelper = true
				break
			}
		}
	}

	if needsObjectHelper {
		extraPackages["\"slices\""] = true
		b.WriteString(`
func matchOneOfObject(raw map[string]json.RawMessage, required []string, allowed []string, constStrings map[string]string) bool {
	for _, k := range required {
		if _, exists := raw[k]; !exists {
			return false
		}
	}
	for k, want := range constStrings {
		v, exists := raw[k]
		if !exists {
			return false
		}
		var got string
		if err := json.Unmarshal(v, &got); err != nil || got != want {
			return false
		}
	}
	if allowed != nil {
		for k := range raw {
			if !slices.Contains(allowed, k) {
				return false
			}
		}
	}
	return true
}
`)
	}

	for _, u := range unions {
		unionName := u.TypeName
		markerMethod := "is" + unionName

		for _, item := range u.OneOf.Items {
			bt := item.TargetSchema()
			if *bt.Type == "object" {
				fmt.Fprintf(&b, "\nfunc (*%s) %s() {}\n", bt.TypeName, markerMethod)
			} else {
				fmt.Fprintf(&b, "\nfunc (%s) %s() {}\n", bt.TypeName, markerMethod)
			}
		}

		var stringBranch, boolBranch, numberBranch *JsonSubSchema
		var objectBranches []*JsonSubSchema
		for _, item := range u.OneOf.Items {
			bt := item.TargetSchema()
			switch *bt.Type {
			case "string":
				stringBranch = bt
			case "boolean":
				boolBranch = bt
			case "integer", "number":
				numberBranch = bt
			case "object":
				objectBranches = append(objectBranches, bt)
			}
		}

		fmt.Fprintf(&b, "\n// Unmarshal%s decodes JSON into the matching concrete %s variant.\n", unionName, unionName)
		fmt.Fprintf(&b, "func Unmarshal%s(data []byte) (%s, error) {\n", unionName, unionName)
		b.WriteString("\ttrimmed := bytes.TrimSpace(data)\n")
		b.WriteString("\tif len(trimmed) == 0 || bytes.Equal(trimmed, []byte(\"null\")) {\n")
		b.WriteString("\t\treturn nil, nil\n")
		b.WriteString("\t}\n")

		if stringBranch != nil {
			b.WriteString("\tif trimmed[0] == '\"' {\n")
			fmt.Fprintf(&b, "\t\tvar v %s\n", stringBranch.TypeName)
			b.WriteString("\t\tif err := json.Unmarshal(trimmed, &v); err != nil {\n")
			b.WriteString("\t\t\treturn nil, err\n")
			b.WriteString("\t\t}\n")
			b.WriteString("\t\treturn v, nil\n")
			b.WriteString("\t}\n")
		}
		if boolBranch != nil {
			b.WriteString("\tif trimmed[0] == 't' || trimmed[0] == 'f' {\n")
			fmt.Fprintf(&b, "\t\tvar v %s\n", boolBranch.TypeName)
			b.WriteString("\t\tif err := json.Unmarshal(trimmed, &v); err != nil {\n")
			b.WriteString("\t\t\treturn nil, err\n")
			b.WriteString("\t\t}\n")
			b.WriteString("\t\treturn v, nil\n")
			b.WriteString("\t}\n")
		}
		if numberBranch != nil {
			b.WriteString("\tif trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9') {\n")
			fmt.Fprintf(&b, "\t\tvar v %s\n", numberBranch.TypeName)
			b.WriteString("\t\tif err := json.Unmarshal(trimmed, &v); err != nil {\n")
			b.WriteString("\t\t\treturn nil, err\n")
			b.WriteString("\t\t}\n")
			b.WriteString("\t\treturn v, nil\n")
			b.WriteString("\t}\n")
		}

		if len(objectBranches) > 0 {
			b.WriteString("\tif trimmed[0] != '{' {\n")
			fmt.Fprintf(&b, "\t\treturn nil, fmt.Errorf(\"cannot unmarshal %%s into %s\", string(trimmed))\n", unionName)
			b.WriteString("\t}\n")
			b.WriteString("\tvar raw map[string]json.RawMessage\n")
			b.WriteString("\tif err := json.Unmarshal(trimmed, &raw); err != nil {\n")
			b.WriteString("\t\treturn nil, err\n")
			b.WriteString("\t}\n")
			b.WriteString("\tmatched := \"\"\n")
			b.WriteString("\tmatchCount := 0\n")

			for _, ob := range objectBranches {
				req := append([]string(nil), ob.Required...)
				sort.Strings(req)
				noExtra := ob.AdditionalProperties != nil && ob.AdditionalProperties.Boolean != nil && !*ob.AdditionalProperties.Boolean
				allowedLit := "nil"
				if noExtra && ob.Properties != nil {
					if len(ob.Properties.SortedPropertyNames) == 0 {
						allowedLit = "[]string{}"
					} else {
						allowedLit = formatStringSliceLiteral(ob.Properties.SortedPropertyNames)
					}
				}
				var constPairs []string
				for _, k := range req {
					if prop, hasProp := ob.Properties.Properties[k]; hasProp {
						if want, isConst := singleStringConst(prop); isConst {
							constPairs = append(constPairs, fmt.Sprintf("%q: %q", k, want))
						}
					}
				}
				constLit := "nil"
				if len(constPairs) > 0 {
					constLit = "map[string]string{" + strings.Join(constPairs, ", ") + "}"
				}

				fmt.Fprintf(&b, "\tif matchOneOfObject(raw, %s, %s, %s) {\n", formatStringSliceLiteral(req), allowedLit, constLit)
				fmt.Fprintf(&b, "\t\tmatched = %q\n", ob.TypeName)
				b.WriteString("\t\tmatchCount++\n")
				b.WriteString("\t}\n")
			}

			b.WriteString("\tswitch matchCount {\n")
			b.WriteString("\tcase 0:\n")
			fmt.Fprintf(&b, "\t\treturn nil, errors.New(\"cannot unmarshal %s: no oneOf variant matched\")\n", unionName)
			b.WriteString("\tcase 1:\n")
			b.WriteString("\t\tswitch matched {\n")
			for _, ob := range objectBranches {
				fmt.Fprintf(&b, "\t\tcase %q:\n", ob.TypeName)
				fmt.Fprintf(&b, "\t\t\tvar v %s\n", ob.TypeName)
				b.WriteString("\t\t\tif err := json.Unmarshal(trimmed, &v); err != nil {\n")
				b.WriteString("\t\t\t\treturn nil, err\n")
				b.WriteString("\t\t\t}\n")
				b.WriteString("\t\t\treturn &v, nil\n")
			}
			b.WriteString("\t\t}\n")
			b.WriteString("\tdefault:\n")
			fmt.Fprintf(&b, "\t\treturn nil, errors.New(\"cannot unmarshal %s: JSON matched multiple oneOf variants\")\n", unionName)
			b.WriteString("\t}\n")
			fmt.Fprintf(&b, "\treturn nil, errors.New(\"cannot unmarshal %s: no oneOf variant matched\")\n", unionName)
		} else {
			fmt.Fprintf(&b, "\treturn nil, fmt.Errorf(\"cannot unmarshal %%s into %s\", string(trimmed))\n", unionName)
		}

		b.WriteString("}\n")
	}

	for _, s := range structsWithOneOf {
		fields := oneOfFieldsForStruct(s)
		fmt.Fprintf(&b, "\nfunc (x *%s) UnmarshalJSON(data []byte) error {\n", s.TypeName)
		fmt.Fprintf(&b, "\ttype Alias %s\n", s.TypeName)
		b.WriteString("\taux := &struct {\n")
		for _, f := range fields {
			switch f.Kind {
			case "direct":
				fmt.Fprintf(&b, "\t\t%s json.RawMessage `json:%q`\n", f.MemberName, f.JSONName)
			case "slice":
				fmt.Fprintf(&b, "\t\t%s []json.RawMessage `json:%q`\n", f.MemberName, f.JSONName)
			case "map":
				fmt.Fprintf(&b, "\t\t%s map[string]json.RawMessage `json:%q`\n", f.MemberName, f.JSONName)
			}
		}
		b.WriteString("\t\t*Alias\n")
		b.WriteString("\t}{\n")
		b.WriteString("\t\tAlias: (*Alias)(x),\n")
		b.WriteString("\t}\n")
		b.WriteString("\tif err := json.Unmarshal(data, aux); err != nil {\n")
		b.WriteString("\t\treturn err\n")
		b.WriteString("\t}\n")
		for _, f := range fields {
			switch f.Kind {
			case "direct":
				fmt.Fprintf(&b, "\tif len(aux.%s) > 0 && !bytes.Equal(bytes.TrimSpace(aux.%s), []byte(\"null\")) {\n", f.MemberName, f.MemberName)
				fmt.Fprintf(&b, "\t\tv, err := Unmarshal%s(aux.%s)\n", f.UnionTypeName, f.MemberName)
				b.WriteString("\t\tif err != nil {\n")
				b.WriteString("\t\t\treturn err\n")
				b.WriteString("\t\t}\n")
				fmt.Fprintf(&b, "\t\tx.%s = v\n", f.MemberName)
				b.WriteString("\t}\n")
			case "slice":
				fmt.Fprintf(&b, "\tif aux.%s != nil {\n", f.MemberName)
				fmt.Fprintf(&b, "\t\tx.%s = make([]%s, len(aux.%s))\n", f.MemberName, f.UnionTypeName, f.MemberName)
				fmt.Fprintf(&b, "\t\tfor i, raw := range aux.%s {\n", f.MemberName)
				fmt.Fprintf(&b, "\t\t\tv, err := Unmarshal%s(raw)\n", f.UnionTypeName)
				b.WriteString("\t\t\tif err != nil {\n")
				b.WriteString("\t\t\t\treturn err\n")
				b.WriteString("\t\t\t}\n")
				fmt.Fprintf(&b, "\t\t\tx.%s[i] = v\n", f.MemberName)
				b.WriteString("\t\t}\n")
				b.WriteString("\t}\n")
			case "map":
				fmt.Fprintf(&b, "\tif aux.%s != nil {\n", f.MemberName)
				fmt.Fprintf(&b, "\t\tx.%s = make(map[string]%s, len(aux.%s))\n", f.MemberName, f.UnionTypeName, f.MemberName)
				fmt.Fprintf(&b, "\t\tfor k, raw := range aux.%s {\n", f.MemberName)
				fmt.Fprintf(&b, "\t\t\tv, err := Unmarshal%s(raw)\n", f.UnionTypeName)
				b.WriteString("\t\t\tif err != nil {\n")
				b.WriteString("\t\t\t\treturn err\n")
				b.WriteString("\t\t\t}\n")
				fmt.Fprintf(&b, "\t\t\tx.%s[k] = v\n", f.MemberName)
				b.WriteString("\t\t}\n")
				b.WriteString("\t}\n")
			}
		}
		b.WriteString("\treturn nil\n")
		b.WriteString("}\n")
	}

	return b.String()
}
