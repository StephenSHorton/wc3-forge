package doodadsdoo

import (
	"bytes"
	"os"
	"reflect"
	"testing"
)

// TestV13RoundTrip lifts a real fixture to version 13 (WC3 2.0), fills the
// v13 per-doodad fields, and checks Encode -> Parse -> Encode is stable.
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
	for i := range f.Doodads {
		var l Light
		l[0] = byte(i)
		f.Doodads[i].V13 = V13Extras{GroupID: uint32(i), Unknown: 7, Roll: 1, Pitch: 2, Lights: []Light{l}}
	}
	enc, err := Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	g, err := Parse(enc)
	if err != nil {
		t.Fatalf("parse v13: %v", err)
	}
	for i := range f.Doodads {
		if !reflect.DeepEqual(g.Doodads[i].V13, f.Doodads[i].V13) {
			t.Fatalf("doodad %d v13 mismatch", i)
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
