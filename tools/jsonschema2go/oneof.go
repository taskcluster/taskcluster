package jsonschema2go

import (
	"fmt"
	"sort"
	"strings"
)

// jsonValueKindForSchemaType maps a JSON Schema type name to its disjoint
// JSON value kind. "integer" and "number" map to the same kind ("number")
// because every JSON integer is also a valid JSON number.
func jsonValueKindForSchemaType(schemaType string) (string, bool) {
	switch schemaType {
	case "string", "boolean", "object", "array", "null":
		return schemaType, true
	case "integer", "number":
		return "number", true
	default:
		return "", false
	}
}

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
		if b.OneOf != nil || b.AnyOf != nil || b.AllOf != nil {
			return false
		}
		if b.PatternProperties != nil && len(b.PatternProperties.Properties) > 0 {
			return false
		}
		switch *b.Type {
		case "object":
			if b.Properties == nil {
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

// allowedStringValues returns the sorted unique set of allowed string values
// when prop constrains its value with a string const or an all-string enum.
func allowedStringValues(prop *JsonSubSchema) []string {
	t := prop.TargetSchema()
	if t == nil {
		return nil
	}
	if t.Const != nil {
		if s, ok := (*t.Const).(string); ok {
			return []string{s}
		}
		return nil
	}
	if len(t.Enum) > 0 {
		seen := make(map[string]bool, len(t.Enum))
		vals := make([]string, 0, len(t.Enum))
		for _, elem := range t.Enum {
			s, ok := elem.(string)
			if !ok {
				return nil
			}
			if !seen[s] {
				seen[s] = true
				vals = append(vals, s)
			}
		}
		sort.Strings(vals)
		return vals
	}
	return nil
}

func disjointStringSlices(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	set := make(map[string]bool, len(a))
	for _, s := range a {
		set[s] = true
	}
	for _, s := range b {
		if set[s] {
			return false
		}
	}
	return true
}

func schemaLabel(s *JsonSubSchema) string {
	if s == nil {
		return "<nil>"
	}
	if s.TypeName != "" {
		return s.TypeName
	}
	if s.Title != nil && *s.Title != "" {
		return *s.Title
	}
	if s.SourceURL != "" {
		return s.SourceURL
	}
	return "<unnamed>"
}

type oneOfBranchProfile struct {
	Schema      *JsonSubSchema
	Label       string
	Kind        string // "string", "boolean", "number", "object"
	Required    []string
	RequiredSet map[string]bool
	ClosedKeys  bool
	Allowed     []string
	AllowedSet  map[string]bool
	EnumStrings map[string][]string
	PropKinds   map[string]string
}

func buildOneOfBranchProfile(unionLabel string, item *JsonSubSchema) (*oneOfBranchProfile, error) {
	b := item.TargetSchema()
	if b == nil {
		return nil, fmt.Errorf("oneOf union %s: nil branch schema", unionLabel)
	}
	label := schemaLabel(b)
	if b.OneOf != nil || b.AnyOf != nil || b.AllOf != nil {
		return nil, fmt.Errorf("oneOf union %s: branch %s uses unsupported composite keyword (oneOf/anyOf/allOf)", unionLabel, label)
	}
	if b.PatternProperties != nil && len(b.PatternProperties.Properties) > 0 {
		return nil, fmt.Errorf("oneOf union %s: branch %s uses unsupported keyword \"patternProperties\"", unionLabel, label)
	}
	if b.Type == nil {
		return nil, fmt.Errorf("oneOf union %s: branch %s has no \"type\"", unionLabel, label)
	}

	kind, ok := jsonValueKindForSchemaType(*b.Type)
	if !ok || (kind != "string" && kind != "boolean" && kind != "number" && kind != "object") {
		return nil, fmt.Errorf("oneOf union %s: branch %s has unsupported type %q", unionLabel, label, *b.Type)
	}

	p := &oneOfBranchProfile{
		Schema:      b,
		Label:       label,
		Kind:        kind,
		RequiredSet: make(map[string]bool),
		AllowedSet:  make(map[string]bool),
		EnumStrings: make(map[string][]string),
		PropKinds:   make(map[string]string),
	}
	if kind != "object" {
		return p, nil
	}
	if b.Properties == nil {
		return nil, fmt.Errorf("oneOf union %s: object branch %s has no \"properties\"", unionLabel, label)
	}

	seenReq := make(map[string]bool, len(b.Required))
	for _, k := range b.Required {
		if !seenReq[k] {
			seenReq[k] = true
			p.Required = append(p.Required, k)
			p.RequiredSet[k] = true
		}
	}
	sort.Strings(p.Required)

	p.ClosedKeys = b.AdditionalProperties != nil && b.AdditionalProperties.Boolean != nil && !*b.AdditionalProperties.Boolean
	if p.ClosedKeys {
		p.Allowed = append([]string(nil), b.Properties.SortedPropertyNames...)
		for _, k := range p.Allowed {
			p.AllowedSet[k] = true
		}
	}

	for _, k := range p.Required {
		prop, hasProp := b.Properties.Properties[k]
		if !hasProp {
			continue
		}
		pt := prop.TargetSchema()
		if pt == nil {
			continue
		}
		if vals := allowedStringValues(pt); len(vals) > 0 {
			p.EnumStrings[k] = vals
		}
		if pt.Type != nil {
			if pk, ok := jsonValueKindForSchemaType(*pt.Type); ok {
				p.PropKinds[k] = pk
			}
		} else if len(p.EnumStrings[k]) > 0 {
			p.PropKinds[k] = "string"
		}
	}
	return p, nil
}

func (p *oneOfBranchProfile) forbidsKey(k string) bool {
	return p.ClosedKeys && !p.AllowedSet[k]
}

// branchesSeparated reports whether two branch profiles are provably disjoint
// under sound necessary conditions and whether separating them requires
// runtime property-kind checking.
func branchesSeparated(a, b *oneOfBranchProfile) (separated bool, needsPropKind bool) {
	if a.Kind != b.Kind {
		return true, false
	}
	if a.Kind != "object" {
		return false, false
	}
	for _, k := range a.Required {
		if b.forbidsKey(k) {
			return true, false
		}
	}
	for _, k := range b.Required {
		if a.forbidsKey(k) {
			return true, false
		}
	}
	for _, k := range a.Required {
		if !b.RequiredSet[k] {
			continue
		}
		if disjointStringSlices(a.EnumStrings[k], b.EnumStrings[k]) {
			return true, false
		}
	}
	for _, k := range a.Required {
		if !b.RequiredSet[k] {
			continue
		}
		ka, oka := a.PropKinds[k]
		kb, okb := b.PropKinds[k]
		if oka && okb && ka != kb {
			return true, true
		}
	}
	return false, false
}

// validateOneOfUnion verifies that every branch of u uses only sound necessary
// conditions and that every pair of branches is provably disjoint at
// generation time. It also returns whether any pair relies on property-kind
// separation.
func validateOneOfUnion(u *JsonSubSchema) ([]*oneOfBranchProfile, bool, error) {
	uLabel := schemaLabel(u)
	profiles := make([]*oneOfBranchProfile, 0, len(u.OneOf.Items))
	for _, item := range u.OneOf.Items {
		p, err := buildOneOfBranchProfile(uLabel, item)
		if err != nil {
			return nil, false, err
		}
		profiles = append(profiles, p)
	}
	needsPropKind := false
	for i := 0; i < len(profiles); i++ {
		for j := i + 1; j < len(profiles); j++ {
			sep, pk := branchesSeparated(profiles[i], profiles[j])
			if !sep {
				return nil, false, fmt.Errorf(
					"oneOf union %s: cannot prove branches %s and %s are disjoint (need different JSON kinds, a key required by one and forbidden by the other, or a shared required key with disjoint string const/enum values or different JSON kinds)",
					uLabel, profiles[i].Label, profiles[j].Label,
				)
			}
			if pk {
				needsPropKind = true
			}
		}
	}
	return profiles, needsPropKind, nil
}

// validateOneOfUnions proves every oneOf schema in the schema set is supported
// and pairwise disjoint before generating Go code.
func validateOneOfUnions(schemaSet *SchemaSet) error {
	urls := make([]string, 0, len(schemaSet.all))
	for u, s := range schemaSet.all {
		if s != nil && s.OneOf != nil && len(s.OneOf.Items) > 0 {
			urls = append(urls, u)
		}
	}
	sort.Strings(urls)
	for _, u := range urls {
		s := schemaSet.all[u]
		if _, _, err := validateOneOfUnion(s); err != nil {
			return err
		}
	}
	return nil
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

func formatStringSliceMapLiteral(m map[string][]string) string {
	if len(m) == 0 {
		return "nil"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, fmt.Sprintf("%q: %s", k, formatStringSliceLiteral(m[k])))
	}
	return "map[string][]string{" + strings.Join(pairs, ", ") + "}"
}

func formatStringMapLiteral(m map[string]string) string {
	if len(m) == 0 {
		return "nil"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, fmt.Sprintf("%q: %q", k, m[k]))
	}
	return "map[string]string{" + strings.Join(pairs, ", ") + "}"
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
	needsPropKindHelper := false
	unionProfiles := make(map[*JsonSubSchema][]*oneOfBranchProfile, len(unions))
	unionNeedsPropKind := make(map[*JsonSubSchema]bool, len(unions))

	for _, u := range unions {
		profiles, pk, err := validateOneOfUnion(u)
		if err != nil {
			continue
		}
		unionProfiles[u] = profiles
		unionNeedsPropKind[u] = pk
		if pk {
			needsPropKindHelper = true
		}
		for _, p := range profiles {
			if p.Kind == "object" {
				needsObjectHelper = true
			}
		}
	}

	if needsObjectHelper {
		extraPackages["\"slices\""] = true
		if needsPropKindHelper {
			b.WriteString(`
func jsonValueKind(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	switch trimmed[0] {
	case '"':
		return "string"
	case 't', 'f':
		return "boolean"
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return "number"
	case '{':
		return "object"
	case '[':
		return "array"
	case 'n':
		return "null"
	default:
		return ""
	}
}

func matchOneOfObject(raw map[string]json.RawMessage, required []string, allowed []string, enumStrings map[string][]string, propKinds map[string]string) bool {
	for _, k := range required {
		if _, exists := raw[k]; !exists {
			return false
		}
	}
	for k, wantVals := range enumStrings {
		v, exists := raw[k]
		if !exists {
			return false
		}
		var got string
		if err := json.Unmarshal(v, &got); err != nil || !slices.Contains(wantVals, got) {
			return false
		}
	}
	for k, wantKind := range propKinds {
		v, exists := raw[k]
		if !exists || jsonValueKind(v) != wantKind {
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
		} else {
			b.WriteString(`
func matchOneOfObject(raw map[string]json.RawMessage, required []string, allowed []string, enumStrings map[string][]string) bool {
	for _, k := range required {
		if _, exists := raw[k]; !exists {
			return false
		}
	}
	for k, wantVals := range enumStrings {
		v, exists := raw[k]
		if !exists {
			return false
		}
		var got string
		if err := json.Unmarshal(v, &got); err != nil || !slices.Contains(wantVals, got) {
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
	}

	for _, u := range unions {
		unionName := u.TypeName
		markerMethod := "is" + unionName
		profiles := unionProfiles[u]

		for _, p := range profiles {
			if p.Kind == "object" {
				fmt.Fprintf(&b, "\nfunc (*%s) %s() {}\n", p.Schema.TypeName, markerMethod)
			} else {
				fmt.Fprintf(&b, "\nfunc (%s) %s() {}\n", p.Schema.TypeName, markerMethod)
			}
		}

		var stringBranch, boolBranch, numberBranch *JsonSubSchema
		var objectProfiles []*oneOfBranchProfile
		for _, p := range profiles {
			switch p.Kind {
			case "string":
				stringBranch = p.Schema
			case "boolean":
				boolBranch = p.Schema
			case "number":
				numberBranch = p.Schema
			case "object":
				objectProfiles = append(objectProfiles, p)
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

		if len(objectProfiles) > 0 {
			b.WriteString("\tif trimmed[0] != '{' {\n")
			fmt.Fprintf(&b, "\t\treturn nil, fmt.Errorf(\"cannot unmarshal %%s into %s\", string(trimmed))\n", unionName)
			b.WriteString("\t}\n")
			b.WriteString("\tvar raw map[string]json.RawMessage\n")
			b.WriteString("\tif err := json.Unmarshal(trimmed, &raw); err != nil {\n")
			b.WriteString("\t\treturn nil, err\n")
			b.WriteString("\t}\n")
			b.WriteString("\tmatched := \"\"\n")
			b.WriteString("\tmatchCount := 0\n")

			for _, op := range objectProfiles {
				allowedLit := "nil"
				if op.ClosedKeys {
					if len(op.Allowed) == 0 {
						allowedLit = "[]string{}"
					} else {
						allowedLit = formatStringSliceLiteral(op.Allowed)
					}
				}
				enumLit := formatStringSliceMapLiteral(op.EnumStrings)
				if needsPropKindHelper {
					var pkMap map[string]string
					if unionNeedsPropKind[u] {
						pkMap = op.PropKinds
					}
					fmt.Fprintf(&b, "\tif matchOneOfObject(raw, %s, %s, %s, %s) {\n",
						formatStringSliceLiteral(op.Required), allowedLit, enumLit, formatStringMapLiteral(pkMap))
				} else {
					fmt.Fprintf(&b, "\tif matchOneOfObject(raw, %s, %s, %s) {\n",
						formatStringSliceLiteral(op.Required), allowedLit, enumLit)
				}
				fmt.Fprintf(&b, "\t\tmatched = %q\n", op.Schema.TypeName)
				b.WriteString("\t\tmatchCount++\n")
				b.WriteString("\t}\n")
			}

			b.WriteString("\tswitch matchCount {\n")
			b.WriteString("\tcase 0:\n")
			fmt.Fprintf(&b, "\t\treturn nil, errors.New(\"cannot unmarshal %s: no oneOf variant matched\")\n", unionName)
			b.WriteString("\tcase 1:\n")
			b.WriteString("\t\tswitch matched {\n")
			for _, op := range objectProfiles {
				fmt.Fprintf(&b, "\t\tcase %q:\n", op.Schema.TypeName)
				fmt.Fprintf(&b, "\t\t\tvar v %s\n", op.Schema.TypeName)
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
