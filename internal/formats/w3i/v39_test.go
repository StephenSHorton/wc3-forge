package w3i

import (
	"bytes"
	"os"
	"reflect"
	"testing"
)

// TestV39RoundTrip lifts a real fixture to file_version 39 (WC3 2.0), fills
// the v39-only fields, and checks Encode -> Parse -> Encode is stable and
// every v39 field survives.
func TestV39RoundTrip(t *testing.T) {
	data, err := os.ReadFile(fixturePathV1_6)
	if err != nil {
		t.Fatal(err)
	}
	info, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	info.FileVersion = FileVersionRefV39
	info.LoadingScreen.Source = 3
	for i := range info.V39.Fog {
		info.V39.Fog[i] = uint32(100 + i)
	}
	for i := range info.V39.Water {
		info.V39.Water[i] = uint32(200 + i)
	}
	for i := range info.Players {
		info.Players[i].HUDSkin = uint32(i + 1)
	}
	enc, err := Encode(info)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(enc)
	if err != nil {
		t.Fatalf("parse v39: %v", err)
	}
	if got.LoadingScreen.Source != 3 || !reflect.DeepEqual(got.V39, info.V39) {
		t.Fatalf("v39 fields lost: source=%d v39=%+v", got.LoadingScreen.Source, got.V39)
	}
	for i := range info.Players {
		if got.Players[i].HUDSkin != info.Players[i].HUDSkin {
			t.Fatalf("player %d hud skin = %d, want %d", i, got.Players[i].HUDSkin, info.Players[i].HUDSkin)
		}
	}
	enc2, err := Encode(got)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(enc, enc2) {
		t.Fatal("v39 re-encode is not byte-stable")
	}
}
