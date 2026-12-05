// dump-map opens a map through the same forge.Session the editor uses and
// writes everything worth studying to a folder as JSON, text and PNG:
// map info, the string table, every custom or edited object (plus the stock
// objects they reference) with TRIGSTR references resolved, placed units and
// doodads, regions, cameras, the trigger tree, the raw map script, terrain
// arrays, and height/pathing images.
//
// Usage:
//
//	go run ./scripts/dump-map <map.w3x | map-folder> <out-dir>
//
// Needs the local WC3 install (CASC) for stock object data; set
// WC3FORGE_WC3_PATH to override C:\Program Files (x86)\Warcraft III.
package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/StephenSHorton/wc3-forge/internal/casc"
	"github.com/StephenSHorton/wc3-forge/internal/forge"
	"github.com/StephenSHorton/wc3-forge/internal/formats/w3e"
	"github.com/StephenSHorton/wc3-forge/internal/formats/wts"
)

var out string

func main() {
	if len(os.Args) < 3 {
		log.Fatalf("usage: dump-map <map> <out-dir>")
	}
	mapPath, outDir := os.Args[1], os.Args[2]
	out = outDir
	must(os.MkdirAll(filepath.Join(out, "objects"), 0o755))

	install := os.Getenv("WC3FORGE_WC3_PATH")
	if install == "" {
		install = `C:\Program Files (x86)\Warcraft III`
	}
	stor, err := casc.Open(filepath.Join(install, "_retail_"))
	if err != nil {
		stor, err = casc.Open(install)
	}
	if err != nil {
		log.Fatalf("open casc: %v", err)
	}
	defer stor.Close()
	forge.SetBaseAssetReader(func(name string) ([]byte, bool, error) {
		clean := strings.ToLower(path.Clean(strings.ReplaceAll(name, "\\", "/")))
		if data, ok, err := forge.Current.ReadFile(clean); err != nil {
			return nil, false, err
		} else if ok {
			return data, true, nil
		}
		return stor.ReadFile(clean)
	})

	s := forge.Current
	if err := s.Open(mapPath); err != nil {
		log.Fatalf("open map: %v", err)
	}
	strs := s.Strings()

	summary := map[string]any{"map": mapPath}

	// Map info + string table.
	writeJSON("info.json", s.Info())
	writeJSON("strings.json", strs)
	summary["map_name"] = strs.Resolve(s.Info().Name)
	summary["strings"] = len(strs)

	// Objects: custom + edited, then the stock rows they reference.
	type kindDef struct {
		name string
		cfg  *forge.KindConfig
	}
	kinds := []kindDef{
		{"units", forge.UnitsConfig()},
		{"items", forge.ItemsConfig()},
		{"abilities", forge.AbilitiesConfig()},
		{"buffs", forge.BuffsConfig()},
		{"upgrades", forge.UpgradesConfig()},
		{"destructables", forge.DestructablesConfig()},
		{"doodads", forge.DoodadsConfig()},
	}
	merged := map[string]map[string]*forge.MergedObject{}
	for _, k := range kinds {
		m, meta, err := forge.MergedObjects(k.cfg)
		if err != nil {
			log.Printf("objects %s: %v", k.name, err)
		}
		foldCrossKindShared(m, meta, k.cfg)
		merged[k.name] = m
	}
	fourCC := regexp.MustCompile(`\b[A-Za-z0-9]{4}\b`)
	referenced := map[string]bool{}
	objCounts := map[string]any{}
	for _, k := range kinds {
		var rows []map[string]any
		ids := sortedIDs(merged[k.name])
		for _, id := range ids {
			o := merged[k.name][id]
			if !o.IsCustom && !o.IsEdited {
				continue
			}
			rows = append(rows, objectRow(o, strs, true))
			for _, v := range o.Fields {
				for _, ref := range fourCC.FindAllString(v, -1) {
					referenced[ref] = true
				}
			}
			for _, lv := range o.LevelFields {
				for _, v := range lv {
					for _, ref := range fourCC.FindAllString(v, -1) {
						referenced[ref] = true
					}
				}
			}
			if o.BaseID != "" {
				referenced[o.BaseID] = true
			}
		}
		writeJSON(filepath.Join("objects", k.name+".json"), rows)
		objCounts[k.name] = len(rows)
	}
	// Stock objects referenced by the custom/edited ones (build lists,
	// trained units, abilities, researches, base types...).
	stockRefs := map[string]any{}
	for _, k := range kinds {
		var rows []map[string]any
		for _, id := range sortedIDs(merged[k.name]) {
			o := merged[k.name][id]
			if o.IsCustom || o.IsEdited || !referenced[id] {
				continue
			}
			rows = append(rows, objectRow(o, strs, false))
		}
		writeJSON(filepath.Join("objects", "stock_referenced_"+k.name+".json"), rows)
		stockRefs[k.name] = len(rows)
	}
	summary["objects_custom_or_edited"] = objCounts
	summary["objects_stock_referenced"] = stockRefs

	// Placed entities.
	if u := s.Units(); u != nil {
		writeJSON("placed_units.json", u)
		summary["placed_units"] = len(u.Entities)
	}
	if d := s.Doodads(); d != nil {
		writeJSON("placed_doodads.json", d)
		counts := map[string]int{}
		for _, x := range d.Doodads {
			counts[x.TypeID]++
		}
		writeJSON("placed_doodads_by_type.json", counts)
		summary["placed_doodads"] = len(d.Doodads)
	}
	if r := s.Regions(); r != nil {
		writeJSON("regions.json", r)
	}
	for _, n := range []string{"war3map.w3c", "war3map.w3s", "war3map.imp"} {
		copyRaw(s, n)
	}

	// Triggers + script.
	if t := s.Triggers(); t != nil {
		writeJSON("triggers.json", t)
	}
	if c := s.TriggersScripts(); c != nil {
		writeJSON("trigger_custom_text.json", c)
	}
	for _, n := range []string{"war3map.j", "scripts/war3map.j", "war3map.lua"} {
		if data, ok, _ := s.ReadFile(n); ok {
			name := filepath.Base(n)
			must(os.WriteFile(filepath.Join(out, name), data, 0o644))
			summary["script"] = name
			summary["script_bytes"] = len(data)
		}
	}

	// Terrain.
	if t := s.Terrain(); t != nil {
		dumpTerrain(t, summary)
	}
	if p := s.PathingMap(); p != nil {
		img := image.NewRGBA(image.Rect(0, 0, p.Width, p.Height))
		for row := 0; row < p.Height; row++ {
			for col := 0; col < p.Width; col++ {
				c := p.Cells[row*p.Width+col]
				// wpm bits: 0x02 no walk, 0x04 no fly, 0x08 no build, 0x40 water(absent=water), 0x20 blight.
				px := color.RGBA{235, 235, 235, 255} // walk + build
				switch {
				case c&0x02 != 0 && c&0x04 != 0:
					px = color.RGBA{20, 20, 20, 255} // blocked for everything
				case c&0x02 != 0:
					px = color.RGBA{70, 70, 120, 255} // no walk (water/cliff), flyable
				case c&0x08 != 0:
					px = color.RGBA{150, 150, 150, 255} // walk, no build
				}
				img.Set(col, p.Height-1-row, px)
			}
		}
		writePNG("pathing.png", img)
		summary["pathing_cells"] = fmt.Sprintf("%dx%d", p.Width, p.Height)
	}

	writeJSON("summary.json", summary)
	b, _ := json.MarshalIndent(summary, "", "  ")
	fmt.Println(string(b))
}

// foldCrossKindShared undoes a keying quirk in forge.MergedObjects: a column
// counts as "shared" when two FourCCs use it anywhere in the metadata, even
// if they belong to different kinds (UnitMetaData covers units AND items, so
// unit HP uhpm and item HP ihtp both claim "hp"). The override then lands
// under the raw FourCC while the stock value stays under the column name.
// For each FourCC-keyed field whose column has exactly one FourCC that
// applies to this kind, move the value onto the column name.
func foldCrossKindShared(m map[string]*forge.MergedObject, meta *forge.ObjectMetadata, cfg *forge.KindConfig) {
	if meta == nil {
		return
	}
	applies := map[string][]string{} // column -> FourCCs applying to this kind
	for i := range meta.Fields {
		f := meta.Fields[i]
		if cfg.AppliesFn != nil && !cfg.AppliesFn(f) {
			continue
		}
		col := strings.ToLower(f.Field)
		applies[col] = append(applies[col], f.ID)
	}
	for _, o := range m {
		for key, val := range o.Fields {
			f, ok := meta.ByID[key]
			if !ok {
				continue
			}
			col := strings.ToLower(f.Field)
			if col == key || len(applies[col]) != 1 || applies[col][0] != key {
				continue
			}
			o.Fields[col] = val
			delete(o.Fields, key)
			if o.Overridden[key] {
				o.Overridden[col] = true
				delete(o.Overridden, key)
			}
			if lv, ok := o.LevelFields[key]; ok {
				o.LevelFields[col] = lv
				delete(o.LevelFields, key)
			}
		}
	}
}

func objectRow(o *forge.MergedObject, strs wts.Strings, withOverrides bool) map[string]any {
	fields := map[string]string{}
	for k, v := range o.Fields {
		if v == "" || v == "_" || v == "-" {
			continue
		}
		fields[k] = resolveAll(strs, v)
	}
	row := map[string]any{
		"id":     o.ID,
		"name":   fields["name"],
		"fields": fields,
	}
	if o.BaseID != "" {
		row["base_id"] = o.BaseID
	}
	if o.IsCustom {
		row["custom"] = true
	}
	if withOverrides {
		var ov []string
		for k, on := range o.Overridden {
			if on {
				ov = append(ov, k)
			}
		}
		sort.Strings(ov)
		row["overridden"] = ov
	}
	if len(o.LevelFields) > 0 {
		lv := map[string]map[uint32]string{}
		for col, m := range o.LevelFields {
			lv[col] = map[uint32]string{}
			for l, v := range m {
				lv[col][l] = resolveAll(strs, v)
			}
		}
		row["levels"] = lv
	}
	return row
}

var trigstr = regexp.MustCompile(`TRIGSTR_-?\d+`)

func resolveAll(strs wts.Strings, v string) string {
	return trigstr.ReplaceAllStringFunc(v, strs.Resolve)
}

func sortedIDs(m map[string]*forge.MergedObject) []string {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func dumpTerrain(te *w3e.File, summary map[string]any) {
	w, h := int(te.Width), int(te.Height)
	heights := make([]float32, len(te.Tiles))
	water := make([]bool, len(te.Tiles))
	ground := make([]uint8, len(te.Tiles))
	layer := make([]uint8, len(te.Tiles))
	ramp := make([]bool, len(te.Tiles))
	minZ, maxZ := float32(1e9), float32(-1e9)
	for i, tp := range te.Tiles {
		z := tp.FinalZ()
		heights[i] = z
		water[i] = tp.HasWater() && tp.WaterZ() > z
		ground[i] = tp.GroundTexIdx()
		layer[i] = tp.LayerHeight
		ramp[i] = tp.HasRamp()
		if z < minZ {
			minZ = z
		}
		if z > maxZ {
			maxZ = z
		}
	}
	writeJSON("terrain.json", map[string]any{
		"note":            "Vertex grids are row-major, row 0 = bottom (south). One vertex per 128 game units. Game X = center_offset[0] + col*128, Y = center_offset[1] + row*128.",
		"tileset":         string(te.Tileset),
		"ground_tilesets": te.GroundTilesets,
		"cliff_tilesets":  te.CliffTilesets,
		"width":           w,
		"height":          h,
		"center_offset":   te.CenterOffset,
		"final_z":         heights,
		"cliff_layer":     layer,
		"ground_texture":  ground,
		"water":           water,
		"ramp":            ramp,
	})
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for row := 0; row < h; row++ {
		for col := 0; col < w; col++ {
			i := row*w + col
			v := uint8(255 * (heights[i] - minZ) / (maxZ - minZ + 1e-6))
			px := color.RGBA{v, v, v, 255}
			if water[i] {
				px = color.RGBA{40, 80, uint8(120 + int(v)/2), 255}
			}
			img.Set(col, h-1-row, px)
		}
	}
	writePNG("height.png", img)
	summary["terrain"] = fmt.Sprintf("%dx%d vertices, tileset %c, z %.0f..%.0f", w, h, te.Tileset, minZ, maxZ)
}

func copyRaw(s *forge.Session, name string) {
	if data, ok, _ := s.ReadFile(name); ok {
		must(os.WriteFile(filepath.Join(out, name), data, 0o644))
	}
}

func writeJSON(name string, v any) {
	b, err := json.MarshalIndent(v, "", " ")
	must(err)
	must(os.WriteFile(filepath.Join(out, name), b, 0o644))
}

func writePNG(name string, img image.Image) {
	f, err := os.Create(filepath.Join(out, name))
	must(err)
	defer f.Close()
	must(png.Encode(f, img))
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
