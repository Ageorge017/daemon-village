package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestCommittedImagesMatchTheSource(t *testing.T) {
	check(t, "../../packs/default", draw())
	check(t, "../../packs/template", template())
}

func check(t *testing.T, dir string, images map[string]image.Image) {
	for name, want := range images {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			t.Errorf("%v: run \"make art\"", err)
			continue
		}
		got, err := png.Decode(f)
		f.Close()
		if err != nil || !same(got, want) {
			t.Errorf("%s differs from its source: run \"make art\"", name)
		}
	}
}

func same(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	for y := range a.Bounds().Dy() {
		for x := range a.Bounds().Dx() {
			r1, g1, b1, a1 := a.At(x, y).RGBA()
			r2, g2, b2, a2 := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				return false
			}
		}
	}
	return true
}

func TestFiguresAreDrawnToSize(t *testing.T) {
	for name, f := range figures {
		p := f.ready().standing()
		for y := range p {
			for x := range p[y] {
				if _, ok := inks[p[y][x]]; !ok && p[y][x] != '.' {
					t.Errorf("%s: unknown colour %q at %d,%d", name, p[y][x], x, y)
				}
			}
		}
	}
}

func TestFonts(t *testing.T) {
	for name, want := range fonts() {
		got, err := os.ReadFile(filepath.Join("../../web/static", name))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s differs from its source: run \"make art\" (%v)", name, err)
		}
		checkFont(t, got)
	}
	checkGlyphs(t, glyphs(false))
	checkGlyphs(t, glyphs(true))
}

func checkFont(t *testing.T, got []byte) {
	if sum(got) != 0xb1b0afba {
		t.Error("the whole file must add up to the TrueType checksum")
	}
	tables := int(binary.BigEndian.Uint16(got[4:]))
	for i := range tables {
		e := got[12+16*i:]
		at, n := binary.BigEndian.Uint32(e[8:]), binary.BigEndian.Uint32(e[12:])
		if int(at+n) > len(got) || at%4 != 0 {
			t.Errorf("table %s is out of place", e[:4])
		}
	}
}

func checkGlyphs(t *testing.T, all map[rune]glyph) {
	for _, r := range "The quick brown fox — 12% × 3 · “ÀÉîõüßçñ” €…✕" {
		if _, ok := all[r]; !ok {
			t.Errorf("no letter %q", r)
		}
	}
	for r := rune(0x20); r < 0x100; r++ {
		if _, ok := all[r]; !ok && (r < 0x7f || r >= 0xa0) {
			t.Errorf("no letter %q", r)
		}
	}
	// Loops must enclose exactly the drawn pixels.
	for r, g := range all {
		area, want := 0, 0
		for _, l := range g.outline() {
			for i, p := range l {
				q := l[(i+1)%len(l)]
				area += q.x*p.y - p.x*q.y
			}
		}
		for _, row := range g.rows {
			for _, c := range row {
				if c == '#' {
					want += 2
				}
			}
		}
		if area != want {
			t.Errorf("%q: outline covers %d half pixels, want %d", r, area, want)
		}
	}
}
