// Package jsonunion decodes json.RawMessage values that hold a JSON Schema
// oneOf union into the concrete Go type they encode, using Go generics.
//
// Previously, callers discriminated such values by hand: unmarshalling into
// a map[string]any and switching on which keys were present, then
// unmarshalling a second time into the concrete type. That was brittle
// (renaming a JSON property silently broke discrimination) and repeated the
// same probing logic at every call site.
//
// Instead, each alternative of a union is declared once as a Variant over
// the concrete type and a marker predicate over its typed fields:
//
//	var contentVariants = []jsonunion.Variant[PayloadContent]{
//		jsonunion.VariantOf[ArtifactContent, PayloadContent](func(c *ArtifactContent) bool {
//			return c.TaskID != ""
//		}),
//		jsonunion.VariantOf[URLContent, PayloadContent](func(c *URLContent) bool {
//			return c.URL != ""
//		}),
//	}
//
// Decode then tries each variant in order and returns the first whose
// marker predicate matches the decoded value. Because the predicates read
// typed struct fields rather than JSON object keys, renaming a field is a
// compile-time-checked change at the declaration site.
package jsonunion

import (
	"encoding/json"
	"fmt"
)

// Variant is one alternative of a oneOf union decoded by Decode. The zero
// value cannot be constructed outside this package; use VariantOf.
type Variant[I any] struct {
	try func(json.RawMessage) (I, bool, error)
}

// VariantOf builds a Variant for the concrete type C, which must implement
// I via *C (for example, C is a struct type whose pointer methods satisfy
// interface I). matches, if non-nil, decides whether a successfully decoded
// *C is the alternative encoded in the JSON value; it typically checks the
// field that is unique to (or required by) that alternative, such as a
// "type" discriminator field or a required property name. If matches is nil,
// any successfully decoded *C matches.
func VariantOf[C any, I any](matches func(*C) bool) Variant[I] {
	return Variant[I]{try: func(raw json.RawMessage) (result I, matched bool, err error) {
		c := new(C)
		if err := json.Unmarshal(raw, c); err != nil {
			// The JSON value cannot be a C at all (for example a JSON
			// string where an object is expected); this variant simply
			// does not apply, so it is not an error for the union as a
			// whole.
			return result, false, nil
		}
		if matches != nil && !matches(c) {
			return result, false, nil
		}
		v, ok := any(c).(I)
		if !ok {
			return result, false, fmt.Errorf("jsonunion: *%T does not implement the union interface", c)
		}
		return v, true, nil
	}}
}

// Decode decodes raw into the first variant (in the order given) whose
// marker predicate matches. It returns an error if no variant matches.
func Decode[I any](raw json.RawMessage, variants ...Variant[I]) (I, error) {
	var zero I
	for _, variant := range variants {
		value, matched, err := variant.try(raw)
		if err != nil {
			return zero, err
		}
		if matched {
			return value, nil
		}
	}
	return zero, fmt.Errorf("jsonunion: no variant matched %s", string(raw))
}

// DecodeAs unmarshals raw into a new C and returns it. It is a small
// convenience wrapper around json.Unmarshal for the common case where only
// one concrete type is expected.
func DecodeAs[C any](raw json.RawMessage) (*C, error) {
	c := new(C)
	if err := json.Unmarshal(raw, c); err != nil {
		return nil, err
	}
	return c, nil
}

// Marshal encodes v as JSON and returns it as a json.RawMessage, for
// building union fields from typed values without manual json.RawMessage
// conversions at the call site.
func Marshal[T any](v T) (json.RawMessage, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

// MarshalIndent is like Marshal but indents the JSON with two spaces.
func MarshalIndent[T any](v T) (json.RawMessage, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}
