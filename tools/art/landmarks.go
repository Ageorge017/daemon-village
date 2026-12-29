package main

import "image"

// Landmarks are as large as a plot. The program draws its own lamp at the
// right (from x 64) and its warning sign over the middle of the building, so
// buildings stay left of that. Each sheet has two frames: open, and dark.

const (
	glass     = 0x90d0e8
	glassDark = 0x282840
)

func openAndDark(draw func(c canvas, dark bool)) image.Image {
	c := newCanvas(plotW*2, plotH)
	for i := range 2 {
		one := newCanvas(plotW, plotH)
		draw(one, i == 1)
		for y := range plotH {
			for x := range plotW {
				c.Set(i*plotW+x, y, one.At(x, y))
			}
		}
	}
	return c
}

func pick(dark bool, yes, no uint32) uint32 {
	if dark {
		return yes
	}
	return no
}

func townHall(c canvas, dark bool) {
	c.box(4, 40, 60, 28, 0xe8dcc0)
	c.rect(5, 44, 58, 2, 0xc0b090)
	roof(c, 1, 32, 66, 10, 0x4878a0, 0x305478)
	// The clock tower.
	c.box(24, 12, 20, 24, 0xe8dcc0)
	c.rect(25, 32, 18, 2, 0xc0b090)
	for i := range 8 {
		c.rect(33-i-1, 4+i, 2*i+4, 1, ink)
		c.rect(33-i, 4+i, 2*i+2, 1, 0x4878a0)
	}
	c.rect(22, 12, 24, 1, ink)
	c.rect(33, 0, 2, 5, ink)
	c.disc(34, 22, 7, 7, ink)
	c.disc(34, 22, 6, 6, pick(dark, 0x606078, 0xfff4c0))
	c.rect(34, 18, 1, 5, ink)
	c.rect(34, 22, 4, 1, ink)
	// A porch with pillars.
	c.box(20, 42, 28, 26, 0xd0c4a8)
	door(c, 27, 48, 20)
	for _, x := range []int{20, 43} {
		c.box(x, 43, 5, 25, cream)
	}
	c.box(17, 40, 34, 5, cream)
	for _, x := range []int{8, 51} {
		c.box(x, 49, 9, 12, pick(dark, glassDark, glass))
		c.rect(x+4, 50, 1, 10, ink)
		c.rect(x+1, 54, 7, 1, ink)
	}
	c.box(16, 66, 36, 4, stone)
	c.box(13, 69, 42, 4, 0xb8b8c8)
}

func townHallLights(c canvas) {
	c.glow(34, 22, 15, warm)
	c.glow(12, 55, 11, warm)
	c.glow(55, 55, 11, warm)
	c.pane(9, 50, 3, 4)
	c.pane(13, 50, 3, 4)
	c.pane(9, 55, 3, 5)
	c.pane(13, 55, 3, 5)
	c.pane(52, 50, 3, 4)
	c.pane(56, 50, 3, 4)
	c.pane(52, 55, 3, 5)
	c.pane(56, 55, 3, 5)
}

func lighthouse(c canvas, dark bool) {
	c.heap(33, 66, 30, 9, 72, ink) // rocks
	c.heap(33, 66, 29, 8, 71, stone)
	for _, r := range [][2]int{{10, 66}, {22, 69}, {46, 69}, {55, 66}} {
		c.rect(r[0], r[1], 6, 1, 0x787890)
	}
	// The keeper's house.
	c.box(40, 49, 22, 18, 0xf0e0c0)
	roof(c, 38, 42, 26, 9, 0xc87838, 0x985020)
	c.box(47, 54, 9, 8, pick(dark, glassDark, glass))
	c.rect(51, 55, 1, 6, ink)
	// The tower gets wider towards the ground.
	for y := 24; y < 67; y++ {
		half := 8 + (y-24)/9
		v := uint32(cream)
		if (y-24)/9%2 == 1 {
			v = 0x3868a8
		}
		c.rect(26-half, y, 2*half, 1, ink)
		c.rect(27-half, y, 2*half-2, 1, v)
		c.rect(26+half-4, y, 3, 1, mixDark(v))
	}
	c.rect(24, 36, 4, 6, ink)
	c.box(20, 54, 11, 13, 0x885030)
	c.rect(27, 60, 2, 2, gold)
	c.box(13, 21, 26, 4, wood) // gallery
	c.box(18, 9, 16, 13, pick(dark, glassDark, 0xfff0a0))
	c.rect(22, 10, 1, 11, ink)
	c.rect(29, 10, 1, 11, ink)
	for i := range 6 {
		c.rect(25-2*i-1, 3+i, 4*i+4, 1, ink)
		c.rect(25-2*i, 3+i, 4*i+2, 1, 0x4868a8)
	}
	c.rect(25, 0, 2, 4, ink)
}

func lighthouseLights(c canvas) {
	c.glow(26, 15, 22, 0xfff0a0)
	c.pane(19, 10, 3, 11)
	c.pane(23, 10, 6, 11)
	c.pane(30, 10, 3, 11)
	c.glow(51, 57, 9, warm)
	c.pane(48, 55, 3, 6)
	c.pane(52, 55, 3, 6)
}

func mixDark(v uint32) uint32 { return (v >> 1 & 0x7f7f7f) + (v >> 2 & 0x3f3f3f) }

func warehouse(c canvas, dark bool) {
	c.box(3, 26, 62, 43, 0xa86848)
	for y := 30; y < 68; y += 4 {
		c.rect(4, y, 60, 1, 0x885038)
	}
	for i := range 14 { // a broad roof
		w := 18 + i*16/13
		c.rect(34-w, 12+i, 2*w, 1, ink)
		c.rect(35-w, 12+i, 2*w-2, 1, 0x688090)
		if i%4 == 3 {
			c.rect(35-w, 12+i, 2*w-2, 1, 0x4c6070)
		}
	}
	c.rect(16, 12, 36, 1, ink)
	c.rect(0, 26, 68, 3, ink)
	c.rect(1, 27, 66, 1, 0x98b0c0)
	c.box(29, 17, 10, 7, pick(dark, glassDark, glass))
	c.rect(8, 35, 52, 34, ink) // the open front
	c.rect(9, 36, 50, 33, pick(dark, 0x181420, 0x584038))
	c.rect(9, 36, 50, 2, pick(dark, 0x100c18, 0x402c28))
	c.box(5, 68, 58, 4, 0xb8b0a0) // loading dock
}

func warehouseLights(c canvas) {
	c.glow(34, 20, 12, warm)
	c.pane(30, 18, 8, 5)
	for _, x := range []int{20, 48} {
		c.glow(x, 46, 13, warm)
	}
}

// crateSteps goes from an empty hall to twelve crates.
func crateSteps() image.Image {
	const w, h, n = 48, 31, 12
	c := newCanvas(w*(n+1), h)
	for f := range n + 1 {
		for i := range f {
			x, y := f*w+i%4*12, h-10-i/4*10
			kind := (i*5 + i/4) % 3
			c.box(x, y, 12, 10, []uint32{woodL, 0xd0a868, wood}[kind])
			c.rect(x+1, y+1, 10, 1, []uint32{0xe0b880, 0xe8c888, woodL}[kind])
			c.rect(x+3, y+4, 6, 1, woodD)
			c.rect(x+3, y+6, 6, 1, woodD)
			c.rect(x+1, y+8, 10, 1, woodD)
		}
	}
	return c
}

func lightsOf(draw func(canvas)) image.Image {
	c := newCanvas(plotW, plotH)
	draw(c)
	return c
}
