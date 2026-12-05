// Package roundtrip holds opt-in byte-for-byte round-trip checks against a
// real map. Set WC3FORGE_ROUNDTRIP_MAP to a .w3x/.w3m path to run them; they
// skip otherwise, so no third-party map has to live in the repo.
package roundtrip

import (
	"bytes"
	"os"
	"testing"

	"github.com/StephenSHorton/wc3-forge/internal/formats/doodadsdoo"
	"github.com/StephenSHorton/wc3-forge/internal/formats/mpq"
	"github.com/StephenSHorton/wc3-forge/internal/formats/unitsdoo"
	"github.com/StephenSHorton/wc3-forge/internal/formats/w3i"
)

func TestRealMapRoundTrip(t *testing.T) {
	path := os.Getenv("WC3FORGE_ROUNDTRIP_MAP")
	if path == "" {
		t.Skip("WC3FORGE_ROUNDTRIP_MAP not set")
	}
	a, err := mpq.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer a.Close()

	cases := []struct {
		name string
		rt   func([]byte) ([]byte, error)
	}{
		{"war3map.w3i", func(b []byte) ([]byte, error) {
			v, err := w3i.Parse(b)
			if err != nil {
				return nil, err
			}
			return w3i.Encode(v)
		}},
		{"war3map.doo", func(b []byte) ([]byte, error) {
			v, err := doodadsdoo.Parse(b)
			if err != nil {
				return nil, err
			}
			return doodadsdoo.Encode(v)
		}},
		{"war3mapUnits.doo", func(b []byte) ([]byte, error) {
			v, err := unitsdoo.Parse(b)
			if err != nil {
				return nil, err
			}
			return unitsdoo.Encode(v)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in, err := a.Read(c.name)
			if err != nil {
				t.Skipf("%s not in map: %v", c.name, err)
			}
			out, err := c.rt(in)
			if err != nil {
				t.Fatalf("round trip: %v", err)
			}
			if !bytes.Equal(in, out) {
				n := len(in)
				if len(out) < n {
					n = len(out)
				}
				i := 0
				for i < n && in[i] == out[i] {
					i++
				}
				t.Fatalf("bytes differ: in=%d out=%d, first difference at %d", len(in), len(out), i)
			}
		})
	}
}
