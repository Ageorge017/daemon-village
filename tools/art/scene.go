package main

import (
	"image"
	"image/color"
	"math/rand"
)

type canvas struct{ *image.NRGBA }

func newCanvas(w, h int) canvas { return canvas{image.NewNRGBA(image.Rect(0, 0, w, h))} }

func (c canvas) rect(x, y, w, h int, v uint32) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			c.Set(i, j, hex(v))
		}
	}
}

// box is a rectangle with an outline inside its edges.
func (c canvas) box(x, y, w, h int, v uint32) {
	c.rect(x, y, w, h, ink)
	c.rect(x+1, y+1, w-2, h-2, v)
}

func (c canvas) disc(cx, cy, rx, ry int, v uint32) { c.heap(cx, cy, rx, ry, cy+ry, v) }

// heap is a disc cut off below the row floor, to rest on the ground.
func (c canvas) heap(cx, cy, rx, ry, floor int, v uint32) {
	for y := -ry; y <= min(ry, floor-cy); y++ {
		for x := -rx; x <= rx; x++ {
			if x*x*ry*ry+y*y*rx*rx <= rx*rx*ry*ry {
				c.Set(cx+x, cy+y, hex(v))
			}
		}
	}
}

// text draws rows of the characters' colours, as in a stamp.
func (c canvas) text(x, y int, rows string) {
	p := 0
	for _, r := range []byte(rows) {
		if r == '\n' {
			y, p = y+1, 0
			continue
		}
		if v, ok := inks[r]; ok {
			c.Set(x+p, y, hex(v))
		}
		p++
	}
}

const (
	ink   = 0x302438
	grass = 0x68a848
	dark  = 0x508838
	light = 0x88c058
	path  = 0xd8b880
	edge  = 0xb08c58
	wood  = 0x986840
	woodL = 0xc09060
	woodD = 0x704828
	stone = 0xa0a0b0
	gold  = 0xf0c040
	cream = 0xf8f4e8
)

// Every home is a picture of one plot. Villagers' feet stand on the line at
// feet, and a street runs along the bottom. A villager with a warning sign is
// 48 pixels tall, so no sign reaches the villagers of the row above.
const (
	plotW  = 80
	plotH  = 88
	feet   = 70
	stallX = 22 // stalls are 42 wide; their villager stands 14 further
)

// home is the art of one plot, drawn on see-through ground.
type home struct {
	draw  func(c canvas)
	lamps func(c canvas)
}

func stall(draw func(canvas, int, int)) home {
	return home{
		func(c canvas) { draw(c, stallX, feet) },
		func(c canvas) { c.glow(stallX+30, feet-26, 13, warm) },
	}
}

const warm = 0xf8b048

var homes = map[string]home{
	"scrap-heap": stall(scrapHeap), "doorstep": stall(doorstep), "camp": stall(camp),
	"crates": stall(crates), "fortune-table": stall(fortuneTent), "pond": stall(pond),
	"mole-hills": stall(moleHills), "gate": stall(gate), "signpost": stall(signpost),
	"clinic": stall(clinic), "medicine-cart": stall(medicineCart),
	"radio-desk": {
		func(c canvas) { radioDesk(c, stallX, feet) },
		func(c canvas) { c.glow(stallX+34, feet-9, 10, 0x90e0a0) }, // the dial
	},
	"post-office": {postOffice, func(c canvas) { c.windows([2]int{15, 46}, [2]int{55, 46}) }},
	"library": {library, func(c canvas) {
		c.windows([2]int{15, 46}, [2]int{55, 46})
		c.glow(40, 27, 9, warm)
	}},
	"cinema": {cinema, func(c canvas) {
		for x := 13; x < 72; x += 13 {
			c.glow(x, 33, 13, 0xf8d068)
		}
		for y := 27; y < 39; y++ { // the pictures on the marquee stay clear
			for x := 13; x < 67; x++ {
				c.Set(x, y, color.NRGBA{255, 240, 200, 70})
			}
		}
	}},
	"watchtower":    {watchtower, func(c canvas) { c.glow(40, 48, 11, warm); c.pane(37, 45, 6, 7) }},
	"cottage":       cottage(0xc87838, 0x985020, 0xf0e0c0, 0),
	"cottage-blue":  cottage(0x4868a8, 0x304878, 0xe0d8d0, 1),
	"cottage-green": cottage(0x589058, 0x386838, 0xe8d8b0, 2),
}

// homePicture is also sprinkled with flowers, different at each home.
func homePicture(name string, h home) image.Image {
	c := newCanvas(plotW, plotH)
	seed := int64(0)
	for _, b := range []byte(name) {
		seed = seed*31 + int64(b)
	}
	rng := rand.New(rand.NewSource(seed))
	for i := range 4 {
		x := 3 + rng.Intn(14)
		if i%2 == 1 {
			x = plotW - x
		}
		c.flower(x, 14+rng.Intn(54), rng.Intn(4))
	}
	h.draw(c)
	return c
}

func homeLights(h home) image.Image {
	c := newCanvas(plotW, plotH)
	h.lamps(c)
	return c
}

func (c canvas) flower(x, y, kind int) {
	v := []uint32{0xf08098, 0xf8d850, 0xf8f0f0, 0xa088e0}[kind]
	c.rect(x-1, y, 3, 1, v)
	c.rect(x, y-1, 1, 3, v)
	c.Set(x, y, hex(0xf0a030))
	c.rect(x, y+2, 1, 2, 0x387038)
}

// pane is glass with a light behind it.
func (c canvas) pane(x, y, w, h int) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			c.Set(i, j, hex(0xfff0a0))
		}
	}
}

func (c canvas) windows(at ...[2]int) {
	for _, w := range at {
		c.glow(w[0]+5, w[1]+5, 11, warm)
	}
	for _, w := range at {
		c.pane(w[0]+1, w[1]+1, 4, 7)
		c.pane(w[0]+6, w[1]+1, 3, 7)
	}
}

// roof is shingled, with a bright ridge and a shadow under the eaves.
func roof(c canvas, x, y, w, h int, v, shade uint32) {
	c.box(x, y, w, h, v)
	c.rect(x+1, y+1, w-2, 1, mixWhite(v))
	for j := y + 4; j < y+h-1; j += 4 {
		c.rect(x+1, j, w-2, 1, shade)
		for i := x + 3 + (j/4%2)*3; i < x+w-1; i += 6 {
			c.rect(i, j-2, 1, 2, shade)
		}
	}
}

func window(c canvas, x, y int) {
	c.box(x, y, 10, 10, 0x90d0e8)
	c.rect(x+5, y+1, 1, 8, ink)
	c.rect(x+2, y+2, 2, 2, 0xf0f8f8)
	c.box(x-1, y+9, 12, 4, wood) // flower box
	for i := range 4 {
		c.rect(x+1+i*2, y+8+i%2, 2, 2, []uint32{0xf08098, 0xf8d850}[i%2])
	}
}

func door(c canvas, x, y, h int) {
	c.box(x, y, 14, h, 0x885030)
	c.rect(x+1, y+1, 12, 1, 0xa86840)
	c.rect(x+7, y+2, 1, h-2, 0x683820)
	c.rect(x+10, y+h/2, 2, 2, gold)
}

func postOffice(c canvas) {
	c.box(8, 33, 64, 34, 0xf0e0c0)
	c.rect(9, 37, 62, 2, 0xc8b090)
	c.box(60, 14, 8, 9, 0xb06850) // chimney
	c.rect(59, 14, 10, 3, ink)
	c.rect(60, 15, 8, 1, 0xc88068)
	roof(c, 3, 19, 74, 18, 0xc84840, 0x983038)
	door(c, 33, 45, 22)
	window(c, 15, 46)
	window(c, 55, 46)
	c.box(28, 22, 24, 14, cream) // envelope
	for i := range 11 {
		c.Set(29+i, 23+i*2/3, hex(0xc84840))
		c.Set(50-i, 23+i*2/3, hex(0xc84840))
	}
	c.box(1, 57, 9, 14, 0x3868c8) // mailbox
	c.rect(2, 58, 7, 2, 0x6890e0)
	c.rect(3, 61, 5, 1, cream)
	c.rect(2, 67, 7, 3, ink)
}

// library has shelves behind its windows and an open book over the door.
func library(c canvas) {
	c.box(8, 33, 64, 34, 0xc89878)
	for j := 41; j < 66; j += 5 { // bricks
		c.rect(9, j, 62, 1, 0xa87858)
		for i := 12 + (j/5%2)*5; i < 71; i += 10 {
			c.rect(i, j+1, 1, 4, 0xa87858)
		}
	}
	roof(c, 3, 25, 74, 12, 0x3f7f78, 0x285850)
	for i := range 12 { // a gable
		c.rect(40-2*i-4, 13+i, 4*i+8, 1, ink)
		c.rect(41-2*i-4, 13+i, 4*i+6, 1, 0xe0c8a8)
	}
	c.rect(36, 12, 8, 1, ink)
	c.rect(16, 25, 48, 1, ink)
	c.box(29, 20, 11, 11, cream) // the book
	c.box(39, 20, 11, 11, cream)
	for j := 23; j < 29; j += 2 {
		c.rect(31, j, 7, 1, 0x90a0b8)
		c.rect(41, j, 7, 1, 0x90a0b8)
	}
	c.rect(29, 31, 21, 2, 0x5c3488)
	door(c, 33, 45, 22)
	for _, x := range []int{15, 55} {
		c.box(x, 45, 11, 15, 0x583828)
		for j := range 2 {
			for i := range 4 {
				c.rect(x+1+i*2+i/2, 47+j*7, 2, 5, []uint32{0xd85868, 0x4890c0, 0xf0c040, 0x58a858, 0x8850b8}[(i+j*3)%5])
			}
			c.rect(x+1, 52+j*7, 9, 1, woodL)
		}
	}
	c.box(1, 62, 9, 4, 0x4890c0) // books to be put away
	c.box(2, 59, 8, 4, 0xd0a038)
	c.box(1, 66, 10, 5, 0x8850b8)
}

func cinema(c canvas) {
	c.box(8, 31, 64, 36, 0x9878b8)
	c.rect(9, 41, 62, 3, 0x786098)
	roof(c, 3, 16, 74, 12, 0x583878, 0x402858)
	c.box(10, 24, 60, 18, gold) // the marquee; its bulbs are scenery
	c.rect(13, 27, 54, 12, ink)
	for i := range 4 {
		c.box(15+i*13, 29, 11, 8, cream)
		c.rect(18+i*13, 31+i%2, 4, 3, []uint32{0xd85868, 0x4890c0, 0x58a858, 0x8850b8}[i])
	}
	door(c, 33, 45, 22)
	c.box(14, 46, 13, 17, 0xd85868)
	c.disc(20, 52, 3, 3, cream)
	c.rect(17, 58, 7, 1, cream)
	c.box(53, 46, 13, 17, 0x4890c0)
	c.rect(57, 49, 5, 6, 0xf8d850)
	c.rect(56, 58, 7, 1, cream)
}

func watchtower(c canvas) {
	const x, top, base = 22, 34, 70
	c.box(x, top, 36, base-top, stone)
	c.rect(x+1, top+1, 5, base-top-2, 0xb8b8c8)
	for j := top + 6; j < base-1; j += 6 {
		c.rect(x+1, j, 34, 1, 0x787890)
		for i := x + 4 + (j/6%2)*5; i < x+35; i += 10 {
			c.rect(i, j, 1, min(6, base-1-j), 0x787890)
		}
	}
	c.rect(x+31, top+1, 4, base-top-2, 0x808098)
	c.box(36, 44, 8, 9, 0xf8d850)
	door(c, 33, 54, 16)
	// Open platform where the owl keeps watch.
	c.box(12, 30, 56, 9, wood)
	c.rect(13, 31, 54, 2, woodL)
	for i := 18; i < 67; i += 7 {
		c.rect(i, 33, 1, 5, woodD)
	}
	for _, i := range []int{17, 59} { // braces
		c.rect(i, 39, 4, 4, ink)
		c.rect(i+1, 39, 2, 3, wood)
	}
}

// cottage is a small house for containers that have no character of their own.
// Each kind has something else in the garden.
func cottage(top, shade, wall uint32, garden int) home {
	draw := func(c canvas) {
		c.box(16, 36, 48, 31, wall)
		c.rect(17, 41, 46, 2, shade)
		c.box(52, 15, 7, 12, 0xa08878) // chimney
		c.rect(51, 15, 9, 3, ink)
		c.rect(52, 16, 7, 1, 0xc8b0a0)
		for i := range 18 { // a sloping roof
			w := 13 + i
			c.rect(40-w, 21+i, 2*w, 1, ink)
			c.rect(41-w, 21+i, 2*w-2, 1, top)
			if i%4 == 3 {
				c.rect(41-w, 21+i, 2*w-2, 1, shade)
			}
		}
		c.rect(27, 20, 26, 1, ink)
		c.rect(28, 21, 24, 1, mixWhite(top))
		c.rect(10, 39, 60, 1, ink)
		door(c, 23, 46, 21)
		window(c, 47, 46)
		switch garden {
		case 0: // sheaves of hay
			for _, x := range []int{61, 69} {
				c.disc(x, 65, 5, 6, ink)
				c.disc(x, 65, 4, 5, 0xf0c850)
				c.rect(x-3, 65, 7, 1, 0xa07030)
				c.rect(x-1, 61, 1, 9, 0xd0a038)
			}
		case 1: // washing on a line
			c.rect(65, 46, 2, 25, ink)
			c.rect(77, 46, 2, 25, ink)
			c.rect(66, 47, 12, 1, cream)
			c.box(67, 47, 5, 9, 0xe08040)
			c.box(72, 47, 5, 7, 0x40b0a8)
		case 2: // vegetable bed
			c.box(58, 63, 20, 8, 0x785030)
			for i := range 4 {
				c.rect(60+i*4, 61, 3, 4, 0x60b860)
				c.rect(61+i*4, 64, 1, 2, 0xf08030)
			}
		}
	}
	return home{draw, func(c canvas) { c.windows([2]int{47, 46}) }}
}

// groundTile repeats in every direction, so no tuft crosses its edge.
func groundTile() image.Image {
	const n = 128
	c := newCanvas(n, n)
	rng := rand.New(rand.NewSource(7)) // fixed, so redrawing gives the same file
	c.rect(0, 0, n, n, grass)
	for range 70 {
		x, y := rng.Intn(n-3), rng.Intn(n-2)
		c.Set(x, y, hex(dark))
		c.Set(x+1, y+1, hex(dark))
		c.Set(x+2, y, hex(light))
	}
	return c
}

func street() image.Image {
	c := newCanvas(80, 14)
	rng := rand.New(rand.NewSource(3))
	c.rect(0, 0, 80, 14, edge)
	c.rect(0, 1, 80, 12, path)
	for range 26 {
		c.rect(rng.Intn(78), 2+rng.Intn(10), 1+rng.Intn(2), 1, edge)
	}
	for range 10 {
		c.rect(rng.Intn(78), 2+rng.Intn(10), 2, 1, 0xe8cc98)
	}
	return c
}

func lane() image.Image {
	c := newCanvas(10, 40)
	rng := rand.New(rand.NewSource(4))
	c.rect(0, 0, 10, 40, edge)
	c.rect(1, 0, 8, 40, path)
	for range 12 {
		c.rect(2+rng.Intn(5), rng.Intn(40), 1+rng.Intn(2), 1, edge)
	}
	return c
}

// river flows down; each frame moves the waves by a quarter of the tile.
func river() image.Image {
	const w, h = 72, 32
	c := newCanvas(w*4, h)
	rng := rand.New(rand.NewSource(5))
	type wave struct{ x, y, n int }
	var waves []wave
	for range 11 {
		waves = append(waves, wave{9 + rng.Intn(46), rng.Intn(h), 4 + rng.Intn(6)})
	}
	for f := range 4 {
		x := f * w
		c.rect(x, 0, w, h, 0xb89868)
		c.rect(x+1, 0, w-2, h, 0xd8c088)
		c.rect(x+4, 0, w-8, h, 0x305890)
		c.rect(x+5, 0, w-10, h, 0x4888c8)
		c.rect(x+5, 0, 3, h, 0x5898d8)
		for i, v := range waves {
			c.rect(x+v.x, (v.y+f*h/4)%h, v.n, 1, []uint32{0x98d0f0, 0x68a8e0}[i%2])
		}
	}
	return c
}

func bridge() image.Image {
	const w, h = 84, 24
	c := newCanvas(w, h)
	c.rect(0, 3, w, 19, ink)
	for x := 1; x < w-1; x += 6 {
		c.rect(x, 4, 5, 17, woodL)
		c.rect(x+4, 4, 1, 17, wood)
	}
	for _, y := range []int{0, 19} { // rails
		c.rect(0, y, w, 5, ink)
		c.rect(1, y+1, w-2, 2, 0xb88858)
		for x := 2; x < w; x += 16 {
			c.box(x, y, 5, 5, woodL)
		}
	}
	return c
}

func mixWhite(v uint32) uint32 { return (v>>1)&0x7f7f7f + 0x7f7f7f }

// glow is a light seen at night. Its opacity is how brightly it is lit.
func (c canvas) glow(cx, cy, r int, v uint32) {
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			d := x*x + y*y
			if d > r*r {
				continue
			}
			a := uint8(60)
			if d < r*r*4/9 {
				a = 110
			}
			if d < r*r/7 {
				a = 170
			}
			if a > c.NRGBAAt(cx+x, cy+y).A {
				o := hex(v)
				c.Set(cx+x, cy+y, color.NRGBA{o.R, o.G, o.B, a})
			}
		}
	}
}
