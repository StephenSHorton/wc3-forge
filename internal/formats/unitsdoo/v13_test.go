package unitsdoo

import (
	"bytes"
	"os"
	"reflect"
	"testing"
)

// TestV13RoundTrip lifts a real fixture to version 13 (WC3 2.0), gives each
// entity a group id, roll, pitch and a light, and checks Encode -> Parse ->
// Encode is stable and the v13 fields survive.
func TestV13RoundTrip(t *testing.T) {
	data, err := os.ReadFile(fixturePathV16)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	f.Version = 13
	for i := range f.Entities {
		var l Light
		for j := range l {
			l[j] = byte(i + j)
		}
		f.Entities[i].V13 = V13Extras{GroupID: uint32(i), Roll: 0.25, Pitch: -0.5, Lights: []Light{l}}
	}
	enc, err := Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	g, err := Parse(enc)
	if err != nil {
		t.Fatalf("parse v13: %v", err)
	}
	if len(g.Entities) != len(f.Entities) {
		t.Fatalf("entity count %d, want %d", len(g.Entities), len(f.Entities))
	}
	for i := range f.Entities {
		if !reflect.DeepEqual(g.Entities[i].V13, f.Entities[i].V13) {
			t.Fatalf("entity %d v13 = %+v, want %+v", i, g.Entities[i].V13, f.Entities[i].V13)
		}
	}
	enc2, err := Encode(g)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(enc, enc2) {
		t.Fatal("v13 re-encode is not byte-stable")
	}
}
