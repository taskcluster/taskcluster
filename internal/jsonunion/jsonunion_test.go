package jsonunion

import (
	"encoding/json"
	"testing"
)

type (
	shape interface {
		Kind() string
	}

	circle struct {
		Radius float64 `json:"radius"`
	}

	square struct {
		Side float64 `json:"side"`
	}

	label string
)

func (c *circle) Kind() string { return "circle" }
func (s *square) Kind() string { return "square" }
func (l *label) Kind() string  { return "label:" + string(*l) }

func TestDecode(t *testing.T) {
	variants := []Variant[shape]{
		VariantOf[circle, shape](func(c *circle) bool { return c.Radius != 0 }),
		VariantOf[square, shape](func(s *square) bool { return s.Side != 0 }),
		VariantOf[label, shape](func(l *label) bool { return *l != "" }),
	}
	testCases := []struct {
		raw  string
		kind string
	}{
		{`{"radius": 2.5}`, "circle"},
		{`{"side": 3}`, "square"},
		{`"hello"`, "label:hello"},
	}
	for _, tc := range testCases {
		got, err := Decode(json.RawMessage(tc.raw), variants...)
		if err != nil {
			t.Fatalf("Decode(%s) returned error: %v", tc.raw, err)
		}
		if got.Kind() != tc.kind {
			t.Errorf("Decode(%s) = %q, want %q", tc.raw, got.Kind(), tc.kind)
		}
	}
}

func TestDecodeNoVariantMatches(t *testing.T) {
	variants := []Variant[shape]{
		VariantOf[circle, shape](func(c *circle) bool { return c.Radius != 0 }),
	}
	for _, raw := range []string{`{"side": 3}`, `123`, `null`, ``} {
		if _, err := Decode(json.RawMessage(raw), variants...); err == nil {
			t.Errorf("Decode(%q) succeeded, want error", raw)
		}
	}
}

func TestDecodeWrongInterface(t *testing.T) {
	// circle does not implement this interface; Decode must return an
	// error rather than panic.
	type other interface{ Other() }
	variants := []Variant[other]{
		VariantOf[circle, other](nil),
	}
	if _, err := Decode(json.RawMessage(`{"radius": 1}`), variants...); err == nil {
		t.Fatal("Decode succeeded, want error for *circle not implementing other")
	}
}

func TestDecodeAsAndMarshal(t *testing.T) {
	c, err := DecodeAs[circle](json.RawMessage(`{"radius": 4}`))
	if err != nil {
		t.Fatalf("DecodeAs returned error: %v", err)
	}
	if c.Radius != 4 {
		t.Errorf("DecodeAs radius = %v, want 4", c.Radius)
	}

	raw, err := MarshalIndent(circle{Radius: 4})
	if err != nil {
		t.Fatalf("MarshalIndent returned error: %v", err)
	}
	roundTripped, err := DecodeAs[circle](raw)
	if err != nil {
		t.Fatalf("DecodeAs(MarshalIndent(...)) returned error: %v", err)
	}
	if *roundTripped != *c {
		t.Errorf("round trip = %#v, want %#v", roundTripped, c)
	}

	compact, err := Marshal(square{Side: 2})
	if err != nil {
		t.Fatalf("Marshal returned error: %v", err)
	}
	if string(compact) != `{"side":2}` {
		t.Errorf("Marshal = %s, want %s", compact, `{"side":2}`)
	}
}
