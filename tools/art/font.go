package main

import (
	"bytes"
	"encoding/binary"
	"maps"
	"slices"
	"unicode/utf16"
)

// The lettering is a TrueType font whose outlines are squares, so text stays
// text. It is crisp when the font size is a multiple of 8 screen pixels.
const (
	unit    = 128 // font units per drawn pixel
	perEm   = 8 * unit
	ascent  = 10 * unit
	descent = 2 * unit
)

type point struct{ x, y int }

// outline walks around the filled pixels and returns closed loops.
func (g glyph) outline() (loops [][]point) {
	on := func(x, y int) bool { // y counts down from the top
		return y >= 0 && y < len(g.rows) && x >= 0 && x < len(g.rows[y]) && g.rows[y][x] == '#'
	}
	next := map[point][]point{} // edges keep the filled side on their right
	var starts []point
	add := func(a, b point) { next[a] = append(next[a], b); starts = append(starts, a) }
	for y, row := range g.rows {
		for x := range row {
			if !on(x, y) {
				continue
			}
			t := g.top - y
			if !on(x, y-1) {
				add(point{x, t}, point{x + 1, t})
			}
			if !on(x+1, y) {
				add(point{x + 1, t}, point{x + 1, t - 1})
			}
			if !on(x, y+1) {
				add(point{x + 1, t - 1}, point{x, t - 1})
			}
			if !on(x-1, y) {
				add(point{x, t - 1}, point{x, t})
			}
		}
	}
	for _, start := range starts {
		var loop []point
		for at := start; len(next[at]) > 0; {
			to := next[at][0]
			next[at] = next[at][1:]
			loop = append(loop, at)
			at = to
		}
		if len(loop) == 0 {
			continue
		}
		var corners []point
		for i, p := range loop {
			a, b := loop[(i+len(loop)-1)%len(loop)], loop[(i+1)%len(loop)]
			if (a.x == p.x) != (p.x == b.x) {
				corners = append(corners, p)
			}
		}
		loops = append(loops, corners)
	}
	return loops
}

func be(vs ...any) []byte {
	var b bytes.Buffer
	for _, v := range vs {
		if err := binary.Write(&b, binary.BigEndian, v); err != nil {
			panic(err) // only fixed-size values are passed
		}
	}
	return b.Bytes()
}

// fonts returns the font files by name.
func fonts() map[string][]byte {
	return map[string][]byte{"village.ttf": font(false), "village-bold.ttf": font(true)}
}

func font(bold bool) []byte {
	all := glyphs(bold)
	weight, style, selection, macStyle := uint16(400), "Regular", uint16(0x40), uint16(0)
	if bold {
		weight, style, selection, macStyle = 700, "Bold", 0x20, 1
	}
	runes := slices.Sorted(maps.Keys(all))
	list := []glyph{{7, []string{"#####", "#...#", "#...#", "#...#", "#...#", "#...#", "#####"}}}
	for _, r := range runes {
		list = append(list, all[r])
	}

	var glyf, loca, hmtx bytes.Buffer
	var maxPoints, maxLoops, maxWidth, total int
	for _, g := range list {
		loca.Write(be(uint32(glyf.Len())))
		advance := (g.width() + 1) * unit
		total += advance
		maxWidth = max(maxWidth, advance)
		loops := g.outline()
		if len(loops) == 0 {
			hmtx.Write(be(uint16(advance), int16(0)))
			continue
		}
		var pts []point
		var ends []uint16
		for _, l := range loops {
			for _, p := range l {
				pts = append(pts, point{p.x * unit, p.y * unit})
			}
			ends = append(ends, uint16(len(pts)-1))
		}
		lo, hi := pts[0], pts[0]
		for _, p := range pts {
			lo = point{min(lo.x, p.x), min(lo.y, p.y)}
			hi = point{max(hi.x, p.x), max(hi.y, p.y)}
		}
		maxPoints, maxLoops = max(maxPoints, len(pts)), max(maxLoops, len(loops))
		hmtx.Write(be(uint16(advance), int16(lo.x)))
		glyf.Write(be(int16(len(loops)), int16(lo.x), int16(lo.y), int16(hi.x), int16(hi.y), ends, uint16(0)))
		glyf.Write(bytes.Repeat([]byte{1}, len(pts))) // every point is on the curve
		last := 0
		for _, p := range pts {
			glyf.Write(be(int16(p.x - last)))
			last = p.x
		}
		last = 0
		for _, p := range pts {
			glyf.Write(be(int16(p.y - last)))
			last = p.y
		}
		for glyf.Len()%4 != 0 {
			glyf.WriteByte(0)
		}
	}
	loca.Write(be(uint32(glyf.Len())))

	tables := map[string][]byte{
		"glyf": glyf.Bytes(), "loca": loca.Bytes(), "hmtx": hmtx.Bytes(),
		"cmap": cmap(runes), "name": names(style),
		"head": be(uint32(0x10000), uint32(0x10000), uint32(0), uint32(0x5f0f3cf5), uint16(3), uint16(perEm),
			int64(0), int64(0), int16(0), int16(-descent), int16(maxWidth), int16(ascent), macStyle, uint16(8), int16(2), int16(1), int16(0)),
		"hhea": be(uint32(0x10000), int16(ascent), int16(-descent), int16(0), uint16(maxWidth), int16(0), int16(0), int16(maxWidth),
			int16(1), int16(0), int16(0), [4]int16{}, int16(0), uint16(len(list))),
		"maxp": be(uint32(0x10000), uint16(len(list)), uint16(maxPoints), uint16(maxLoops), uint16(0), uint16(0), uint16(2), [8]uint16{}),
		"post": be(uint32(0x30000), uint32(0), int16(-unit), int16(unit), uint32(0), [4]uint32{}),
		"OS/2": be(uint16(4), int16(total/len(list)), weight, uint16(5), uint16(0),
			int16(4*unit), int16(4*unit), int16(0), int16(unit), int16(4*unit), int16(4*unit), int16(0), int16(4*unit), int16(unit), int16(3*unit), int16(0),
			[10]byte{}, [4]uint32{3, 0, 0, 0}, []byte("DMVL"), selection, uint16(runes[0]), uint16(runes[len(runes)-1]),
			int16(ascent), int16(-descent), int16(0), uint16(ascent), uint16(descent), [2]uint32{1, 0},
			int16(5*unit), int16(7*unit), uint16(0), uint16(32), uint16(1)),
	}
	return assemble(tables)
}

// cmap maps characters to glyphs, one segment per run of neighbours.
func cmap(runes []rune) []byte {
	type segment struct{ from, to, glyph int }
	var segs []segment
	for i, r := range runes {
		if n := len(segs); n > 0 && segs[n-1].to == int(r)-1 {
			segs[n-1].to++
		} else {
			segs = append(segs, segment{int(r), int(r), i + 1})
		}
	}
	segs = append(segs, segment{0xffff, 0xffff, 0x10000})
	var ends, starts, deltas, offsets []uint16
	for _, s := range segs {
		ends = append(ends, uint16(s.to))
		starts = append(starts, uint16(s.from))
		deltas = append(deltas, uint16(s.glyph-s.from))
		offsets = append(offsets, 0)
	}
	n, power, log := len(segs), 1, 0
	for power*2 <= n {
		power, log = power*2, log+1
	}
	return be(uint16(0), uint16(1), uint16(3), uint16(1), uint32(12),
		uint16(4), uint16(16+8*n), uint16(0), uint16(2*n), uint16(2*power), uint16(log), uint16(2*(n-power)),
		ends, uint16(0), starts, deltas, offsets)
}

func names(style string) []byte {
	var records, text []byte
	list := []struct {
		id    int
		value string
	}{{0, "CC0 1.0 Universal"}, {1, "Daemon Village"}, {2, style}, {3, "Daemon Village " + style}, {4, "Daemon Village " + style}, {5, "Version 1.0"}, {6, "DaemonVillage-" + style}}
	for _, n := range list {
		s := be(utf16.Encode([]rune(n.value)))
		records = append(records, be(uint16(3), uint16(1), uint16(0x409), uint16(n.id), uint16(len(s)), uint16(len(text)))...)
		text = append(text, s...)
	}
	return slices.Concat(be(uint16(0), uint16(len(list)), uint16(6+12*len(list))), records, text)
}

func sum(b []byte) (s uint32) {
	for i := 0; i < len(b); i += 4 {
		var word [4]byte
		copy(word[:], b[i:])
		s += binary.BigEndian.Uint32(word[:])
	}
	return s
}

func assemble(tables map[string][]byte) []byte {
	tags := slices.Sorted(maps.Keys(tables))
	n, power, log := len(tags), 1, 0
	for power*2 <= n {
		power, log = power*2, log+1
	}
	out := be(uint32(0x10000), uint16(n), uint16(16*power), uint16(log), uint16(16*(n-power)))
	var body []byte
	head := 0
	for _, tag := range tags {
		t := tables[tag]
		at := 12 + 16*n + len(body)
		if tag == "head" {
			head = at
		}
		out = append(out, slices.Concat([]byte(tag), be(sum(t), uint32(at), uint32(len(t))))...)
		body = append(body, t...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	out = append(out, body...)
	binary.BigEndian.PutUint32(out[head+8:], 0xb1b0afba-sum(out))
	return out
}
