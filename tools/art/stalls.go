package main

import "image"

// Each stall is 42 pixels wide. A villager stands at x+14 with its feet at y,
// so the left side is a backdrop and the props go from x+27 on. The moving part
// is scenery with five frames: at rest, then four at work.
//
// Red on white is kept for warning signs, so no stall uses it.

// ground is a patch of floor under a stall.
func ground(c canvas, x, y int, v, line uint32) {
	c.box(x, y-6, 40, 10, line)
	c.rect(x+1, y-5, 38, 7, v)
	for i := x + 5; i < x+38; i += 9 {
		c.rect(i, y-3, 3, 1, line)
		c.rect(i+4, y, 2, 1, line)
	}
}

// lantern hangs on a post at the back; the home's lights glow here at night.
func lantern(c canvas, x, y int) {
	c.rect(x+29, y-33, 3, 28, ink)
	c.rect(x+30, y-32, 1, 26, woodL)
	c.box(x+27, y-31, 7, 9, 0xf8d058)
	c.rect(x+30, y-29, 1, 5, 0xfff4c0)
	c.rect(x+28, y-32, 5, 1, ink)
}

// frames draws a five-frame strip.
func frames(w, h int, draw func(c canvas, x, frame int)) image.Image {
	c := newCanvas(w*5, h)
	for i := range 5 {
		one := newCanvas(w, h)
		draw(one, 0, i)
		for y := range h {
			for x := range w {
				c.Set(i*w+x, y, one.At(x, y))
			}
		}
	}
	return c
}

func scrapHeap(c canvas, x, y int) {
	ground(c, x, y, 0xa89078, 0x887058)
	lantern(c, x, y)
	c.heap(x+11, y-8, 11, 14, y-2, ink)
	c.heap(x+11, y-8, 10, 13, y-2, 0x788098)
	c.heap(x+22, y-7, 7, 8, y-2, ink)
	c.heap(x+22, y-7, 6, 7, y-2, 0x986850)
	c.disc(x+5, y-17, 5, 5, ink) // cog
	c.disc(x+5, y-17, 4, 4, 0xb8c0d0)
	c.disc(x+5, y-17, 1, 1, ink)
	c.box(x+11, y-26, 6, 10, 0xc89030)
	c.rect(x+12, y-23, 4, 1, 0x986820)
	c.box(x+18, y-19, 9, 5, 0x5890a8)
}

func chargingPost() image.Image {
	return frames(14, 26, func(c canvas, x, i int) {
		c.box(3, 5, 9, 20, 0xe8e8f0)
		c.rect(9, 6, 2, 18, 0xb0b4c8)
		c.box(2, 22, 11, 4, stone)
		bolt := []uint32{0x606880, 0x60e080, 0xf8f090, 0x60e080, 0xf8f090}[i]
		c.box(4, 7, 6, 10, 0x343c54)
		for j, dx := range []int{2, 1, 0, 0, 2, 1, 0} {
			c.rect(5+dx, 8+j, 2, 1, bolt)
		}
		c.rect(7, 2, 1, 4, ink)
		if i > 0 { // sparks
			for _, s := range [][3]int{{1, 4, 0}, {12, 2, 1}, {4, 1, 1}, {10, 5, 0}, {0, 9, 1}} {
				if s[2] == i%2 {
					c.rect(s[0], s[1], 2, 1, 0xf8f090)
				}
			}
		}
	})
}

func doorstep(c canvas, x, y int) {
	c.box(x+1, y-38, 38, 35, 0xd8d0e0) // the front of a grand house
	c.rect(x+2, y-37, 36, 3, 0xb0a8c0)
	for j := y - 30; j < y-6; j += 5 {
		c.rect(x+2, j, 36, 1, 0xc0b8cc)
	}
	c.box(x+5, y-31, 18, 28, 0x305848)
	c.rect(x+7, y-29, 6, 11, 0x407860)
	c.rect(x+15, y-29, 6, 11, 0x407860)
	c.rect(x+13, y-15, 2, 2, gold)
	roof(c, x, y-41, 40, 7, 0x4868a0, 0x304878)
	c.box(x+27, y-31, 7, 9, 0xf8d058)
	c.rect(x+30, y-29, 1, 5, 0xfff4c0)
	c.box(x, y-6, 40, 6, 0xd0c8d0)
	c.rect(x+1, y-5, 38, 1, cream)
	c.box(x-1, y-1, 42, 5, 0xb8b0b8)
	c.rect(x, y, 40, 1, 0xe0d8e0)
}

func serviceBell() image.Image {
	return frames(14, 22, func(c canvas, x, i int) {
		c.box(3, 13, 9, 9, wood) // stand
		c.rect(4, 14, 7, 1, woodL)
		c.box(2, 11, 11, 3, woodL)
		tilt := []int{0, -1, 0, 1, 0}[i]
		c.disc(7+tilt, 9, 5, 5, ink)
		c.disc(7+tilt, 9, 4, 4, gold)
		c.rect(5+tilt, 6, 2, 3, 0xfff0a0)
		c.rect(2, 10, 11, 2, ink)
		c.rect(3, 10, 9, 1, 0xc89030)
		c.rect(7+tilt, 3, 1, 2, ink)
		c.rect(0, 12, 14, 0, ink)
		if i > 0 { // ringing
			d := i % 2
			c.rect(1-d, 5-d, 1, 3, cream)
			c.rect(12+d, 5-d, 1, 3, cream)
			c.rect(3, 1-d, 2, 1, cream)
			c.rect(10, 1-d, 2, 1, cream)
		}
	})
}

func radioDesk(c canvas, x, y int) {
	ground(c, x, y, 0xb0a090, 0x887868)
	c.box(x+1, y-36, 25, 30, 0x487890) // wall with a map of the airwaves
	c.rect(x+2, y-35, 23, 2, 0x6898b0)
	for i := range 21 {
		c.rect(x+3+i, y-28+[]int{0, -2, -3, -2, 0, 2, 3, 2}[i%8], 1, 2, 0x90e0d0)
	}
	c.rect(x+3, y-20, 21, 1, 0x386078)
}

func antenna() image.Image {
	return frames(16, 38, func(c canvas, x, i int) {
		c.rect(7, 6, 3, 20, ink)
		c.rect(8, 6, 1, 20, 0xc8d0e0)
		for j := 9; j < 24; j += 5 {
			c.rect(5, j, 7, 1, ink)
		}
		c.disc(8, 5, 2, 2, ink)
		c.rect(7, 4, 3, 3, []uint32{0x883040, 0xf85858, 0xf8a0a0, 0xf85858, 0xf8a0a0}[i])
		c.box(1, 24, 14, 13, woodL) // the set
		c.rect(2, 34, 12, 2, wood)
		c.disc(5, 30, 2, 2, ink)
		c.rect(9, 27, 4, 3, []uint32{0x485068, 0x60e080, 0xf8d050, 0x60e080, 0xf8d050}[i])
		c.rect(9, 32, 4, 1, ink)
		if i > 0 { // waves
			r := 2 + (i-1)%4
			for d := -1; d <= 1; d++ {
				c.Set(8-r-1+d*d, 5+d*2, hex(cream))
				c.Set(8+r+1-d*d, 5+d*2, hex(cream))
				c.Set(8-r-1+d*d, 5+d, hex(cream))
				c.Set(8+r+1-d*d, 5+d, hex(cream))
			}
		}
	})
}

func camp(c canvas, x, y int) {
	ground(c, x, y, 0x90a860, 0x688048)
	for i := range 31 { // canvas tent
		w := i * 14 / 30
		c.rect(x+14-w-1, y-36+i, 2*w+3, 1, ink)
		c.rect(x+14-w, y-36+i, w+1, 1, 0xf0a050)
		c.rect(x+15, y-36+i, w, 1, 0xc87830)
		if i > 10 {
			f := (i - 10) / 3
			c.rect(x+14-f, y-36+i, 2*f+1, 1, 0x583828)
		}
	}
	c.rect(x, y-6, 30, 1, ink)
	c.rect(x+14, y-39, 1, 4, ink)
	c.rect(x+15, y-39, 5, 3, 0x40a090)
	lantern(c, x, y)
}

func mapBoard() image.Image {
	return frames(14, 26, func(c canvas, x, i int) {
		c.rect(2, 14, 2, 12, ink)
		c.rect(10, 14, 2, 12, ink)
		c.box(0, 1, 14, 16, 0xf0d8a0)
		c.rect(1, 2, 12, 1, cream)
		c.rect(2, 10, 5, 4, 0x80b868)
		c.rect(8, 4, 4, 4, 0x78b8d8)
		route := [][2]int{{3, 12}, {5, 10}, {7, 9}, {9, 11}, {11, 13}}
		for k, p := range route {
			if k < i+1 {
				c.rect(p[0], p[1], 1, 1, 0x803020)
			}
		}
		if i > 0 { // the pin moves along the route
			p := route[i]
			c.rect(p[0]-1, p[1]-3, 3, 2, 0xe04848)
			c.Set(p[0], p[1]-1, hex(ink))
		}
	})
}

func crates(c canvas, x, y int) {
	ground(c, x, y, 0xa8a098, 0x807870)
	for i := x; i < x+40; i += 8 { // fence
		c.box(i, y-27, 7, 22, woodL)
		c.rect(i+4, y-26, 2, 20, wood)
		c.rect(i+2, y-28, 3, 1, ink)
		c.rect(i+2, y-27, 3, 1, woodL)
	}
	c.rect(x, y-21, 40, 2, woodD)
	c.rect(x, y-11, 40, 2, woodD)
	lantern(c, x, y)
}

func catCrate() image.Image {
	return frames(14, 24, func(c canvas, x, i int) {
		if i > 0 { // a mouse looks out
			up := []int{0, 3, 6, 6, 3}[i]
			y := 13 - up
			c.disc(7, y+3, 5, 4, ink)
			c.disc(3, y, 2, 2, ink)
			c.disc(11, y, 2, 2, ink)
			c.disc(7, y+3, 4, 3, 0xc8b8b0)
			c.rect(3, y, 1, 1, 0xf090a0)
			c.rect(11, y, 1, 1, 0xf090a0)
			c.rect(5, y+2, 1, 2, ink)
			c.rect(9, y+2, 1, 2, ink)
			c.rect(7, y+4, 1, 1, 0xf090a0)
		}
		c.box(0, 12, 14, 12, wood)
		c.rect(1, 13, 12, 2, woodL)
		c.rect(1, 17, 12, 1, woodD)
		c.rect(1, 21, 12, 1, woodD)
		c.rect(3, 15, 2, 8, woodL)
		c.rect(9, 15, 2, 8, woodL)
	})
}

// fortuneTent is the smaller tent for one stall. The ball glows while she works.
func fortuneTent(c canvas, x, y int) {
	c.box(x+1, y-36, 38, 34, 0x5c3488)
	for i := range 36 {
		if i/6%2 == 0 {
			c.rect(x+2+i, y-35, 1, 32, 0x6c3c9c)
		}
	}
	for _, s := range [][2]int{{5, -25}, {31, -24}, {22, -28}} {
		c.rect(x+s[0], y+s[1], 3, 1, 0xf8d058)
		c.rect(x+s[0]+1, y+s[1]-1, 1, 3, 0xf8d058)
	}
	c.rect(x, y-41, 40, 8, ink)
	for i := range 38 { // scalloped awning
		v, drop := uint32(0xf8d058), 0
		if i/6%2 == 0 {
			v = 0x9860c8
		}
		if k := i % 6; k > 0 && k < 5 {
			drop = 2
		}
		c.rect(x+1+i, y-33, 1, drop+1, ink)
		c.rect(x+1+i, y-40, 1, 6+drop, v)
		c.rect(x+1+i, y-40, 1, 1, mixWhite(v))
	}
	c.box(x-1, y-6, 42, 10, 0xc84858) // rug
	c.rect(x, y+1, 40, 2, 0xa02c40)
	for i := x + 3; i < x+38; i += 7 {
		c.rect(i, y-2, 3, 1, 0xf8d058)
	}
	c.box(x+26, y-12, 14, 14, 0x304c98) // table
	c.rect(x+27, y-11, 12, 2, 0x4878d8)
	for i := x + 28; i < x+39; i += 3 {
		c.rect(i, y-8, 1, 8, 0x243c78)
	}
	c.rect(x+27, y, 12, 1, 0xf8d058)
	c.rect(x+30, y-13, 6, 2, gold)
}

func crystalBall() image.Image {
	return frames(16, 16, func(c canvas, _, i int) {
		const x, y = 8, 8
		body, deep, mist := uint32(0x6898c8), uint32(0x406098), uint32(0x90b8d8)
		if i > 0 {
			body, deep, mist = 0xa0f0f8, 0x58b8e0, 0xf0a0f8
			if i%2 == 0 {
				body, deep, mist = 0xc8f8f8, 0x80c8f0, 0xf8d0f8
			}
		}
		c.disc(x, y, 7, 7, ink)
		c.disc(x, y, 6, 6, deep)
		c.disc(x-1, y-1, 5, 5, body)
		at := [5][2]int{{1, 2}, {-3, 1}, {0, -3}, {3, 0}, {0, 3}}[i]
		c.rect(x+at[0]-2, y+at[1], 4, 2, mist)
		c.rect(x-at[0], y-at[1], 3, 1, mist)
		c.rect(x-4, y-4, 2, 2, 0xffffff)
		if i > 0 {
			for _, s := range [][2]int{{-8, -6}, {7, -7}, {-7, 6}, {7, 5}} {
				if (s[0]+s[1]+i)%2 == 0 {
					c.Set(x+s[0], y+s[1], hex(0xf8f0a0))
				}
			}
		}
	})
}

func pond(c canvas, x, y int) {
	c.disc(x+20, y-5, 20, 9, 0xb89868)
	c.disc(x+20, y-5, 19, 8, 0x305890)
	c.disc(x+20, y-5, 18, 7, 0x4888c8)
	c.disc(x+16, y-8, 9, 2, 0x68a8e0)
	for _, r := range [][2]int{{1, 24}, {5, 30}, {9, 22}, {25, 20}, {36, 24}} { // reeds
		c.rect(x+r[0], y-r[1], 1, r[1]-6, 0x387038)
		c.rect(x+r[0]-1, y-r[1]-5, 3, 7, ink)
		c.rect(x+r[0], y-r[1]-4, 1, 5, 0x986840)
	}
	c.disc(x+34, y-3, 3, 1, 0x58a858) // lily pad
	c.rect(x+33, y-5, 2, 1, 0xf090a0)
	lantern(c, x, y)
}

// ripples spread on the pond under the mosquito.
func ripples() image.Image {
	return frames(34, 9, func(c canvas, x, i int) {
		if i == 0 {
			c.rect(20, 3, 6, 1, 0x98d0f0)
			c.rect(4, 5, 4, 1, 0x98d0f0)
			return
		}
		r := i * 4
		for a := -r; a <= r; a++ {
			if h := r*r - a*a; h >= 0 {
				d := 0
				for (d+1)*(d+1)*16 <= h {
					d++
				}
				c.Set(17+a, 4-d, hex(0xc8f0f8))
				c.Set(17+a, 4+d, hex(0xc8f0f8))
			}
		}
	})
}

func moleHills(c canvas, x, y int) {
	ground(c, x, y, 0xa07850, 0x785030)
	for _, m := range [][4]int{{8, -8, 10, 14}, {24, -7, 8, 9}} {
		c.heap(x+m[0], y+m[1], m[2]+1, m[3]+1, y-1, ink)
		c.heap(x+m[0], y+m[1], m[2], m[3], y-1, 0x906040)
		c.heap(x+m[0]-2, y+m[1]-2, m[2]-3, m[3]-4, y-1, 0xa87850)
	}
	c.rect(x, y-1, 40, 1, 0x785030)
	c.heap(x+14, y-7, 9, 11, y-1, ink) // tunnel
	c.heap(x+14, y-6, 8, 10, y-1, 0x382418)
	c.rect(x+4, y-29, 1, 8, ink) // flag
	c.rect(x+5, y-29, 6, 4, 0x40a090)
	lantern(c, x, y)
}

func dirtPile() image.Image {
	return frames(14, 22, func(c canvas, x, i int) {
		c.rect(7, 3, 2, 14, ink) // shovel
		c.rect(7, 3, 1, 13, woodL)
		c.rect(5, 2, 6, 2, ink)
		c.disc(7, 19, 7, 5, ink)
		c.disc(7, 19, 6, 4, 0x906040)
		c.disc(5, 18, 3, 2, 0xb08058)
		c.rect(0, 21, 14, 1, ink)
		if i > 0 {
			for k := range 4 {
				t := (i + k) % 4
				px := 1 + k*3 + t%2
				c.rect(px, 14-[]int{0, 5, 7, 3}[t], 2, 2, 0x906040)
			}
		}
	})
}

func gate(c canvas, x, y int) {
	ground(c, x, y, 0xa8a8b0, 0x808090)
	c.box(x, y-37, 27, 32, stone) // an arch with a portcullis
	c.rect(x+1, y-36, 25, 2, 0xc8c8d8)
	for i := range 4 {
		c.box(x+i*7, y-41, 6, 6, stone)
	}
	c.disc(x+13, y-20, 10, 11, ink)
	c.rect(x+3, y-20, 21, 15, ink)
	for i := x + 5; i < x+24; i += 4 {
		c.rect(i, y-28, 1, 23, 0x808898)
	}
	for j := y - 25; j < y-6; j += 5 {
		c.rect(x+4, j, 19, 1, 0x808898)
	}
	lantern(c, x, y)
}

func sentryBox() image.Image {
	return frames(14, 26, func(c canvas, x, i int) {
		c.box(1, 6, 12, 20, 0x3868c8)
		for k := range 4 { // striped, but never red on white
			c.rect(2, 9+k*5, 10, 2, 0xf0c040)
		}
		c.box(4, 11, 6, 15, 0x282038)
		c.rect(0, 5, 14, 2, ink)
		c.rect(3, 3, 8, 2, ink)
		c.rect(4, 4, 6, 2, 0x6890e0)
		c.disc(7, 2, 2, 2, ink)
		c.rect(6, 1, 3, 3, []uint32{0x486048, 0x60f080, 0xc0ffc0, 0x60f080, 0xc0ffc0}[i])
		if i > 0 && i%2 == 0 {
			c.rect(2, 1, 2, 1, 0xc0ffc0)
			c.rect(11, 1, 2, 1, 0xc0ffc0)
		}
	})
}

func signpost(c canvas, x, y int) {
	ground(c, x, y, 0xc8b080, 0x988058)
	c.rect(x+3, y-37, 2, 32, ink) // ladder
	c.rect(x+13, y-37, 2, 32, ink)
	c.rect(x+4, y-37, 1, 31, woodL)
	c.rect(x+13, y-37, 1, 31, woodL)
	for j := y - 34; j < y-6; j += 5 {
		c.rect(x+5, j, 8, 2, woodL)
		c.rect(x+5, j+2, 8, 1, ink)
	}
	c.box(x+18, y-13, 8, 8, 0x4878d8) // paint pots
	c.rect(x+19, y-12, 6, 2, 0x90b0f0)
	c.box(x+20, y-19, 7, 7, 0xf0a030)
	c.rect(x+21, y-18, 5, 2, 0xf8d090)
	lantern(c, x, y)
}

func signs() image.Image {
	return frames(15, 28, func(c canvas, x, i int) {
		c.rect(6, 1, 3, 27, ink)
		c.rect(7, 2, 1, 25, woodL)
		board := func(y int, left bool, v uint32) {
			c.box(1, y, 13, 7, v)
			c.rect(4, y+3, 7, 1, cream)
			d := 1
			px := 9
			if left {
				d, px = -1, 5
			}
			for k := range 3 {
				c.rect(px+d*(1-k)+d, y+3-k+0, 1, 2*k+1, cream)
			}
		}
		colors := []uint32{0x4878d8, 0x388048, 0xc87828, 0x8850b8}
		board(3, i%2 == 0, colors[i%4])
		board(12, i%2 == 1, colors[(i+1)%4])
	})
}

func clinic(c canvas, x, y int) {
	ground(c, x, y, 0xb0c8b8, 0x809888)
	c.box(x, y-34, 40, 30, 0xe8f0e8) // a white tent with a green cross
	for i := x + 5; i < x+40; i += 7 {
		c.rect(i, y-33, 1, 28, 0xc8d8d0)
	}
	for i := range 8 {
		c.rect(x+7-i, y-41+i, 26+2*i, 1, 0x58a878)
	}
	c.rect(x+7, y-42, 26, 1, ink)
	c.rect(x, y-33, 40, 1, ink)
	c.rect(x+1, y-32, 38, 1, 0xa8c0b0)
	c.rect(x+17, y-41, 6, 6, cream)
	c.rect(x+19, y-41, 2, 6, 0x388048)
	c.rect(x+17, y-39, 6, 2, 0x388048)
	c.box(x+27, y-31, 7, 9, 0xf8d058)
	c.rect(x+30, y-29, 1, 5, 0xfff4c0)
}

func heartMonitor() image.Image {
	return frames(15, 20, func(c canvas, x, i int) {
		c.rect(6, 12, 3, 7, ink)
		c.rect(2, 18, 11, 2, ink)
		c.box(0, 0, 15, 13, 0xc8d0e0)
		c.box(2, 2, 11, 9, 0x183830)
		pulse := []int{0, 0, 0, -1, -3, 2, 0, 0, 0}
		for k := range 9 {
			dy := 0
			if i > 0 {
				dy = pulse[(k+9-i*2)%9]
			}
			c.rect(3+k, 6+dy, 1, 1, 0x60f080)
		}
	})
}

func medicineCart(c canvas, x, y int) {
	ground(c, x, y, 0xb8b0c0, 0x888098)
	c.box(x+1, y-33, 27, 28, 0x407888) // shelves
	for _, j := range []int{-24, -15} {
		c.rect(x+2, y+j, 25, 2, woodL)
	}
	for i := range 6 {
		v := []uint32{0xf08098, 0x60c8a0, 0xf8d058, 0x90a0f0, 0xf0a050, 0xb080e0}
		c.rect(x+4+i*4, y-29, 2, 5, v[i])
		c.rect(x+4+i*4, y-30, 2, 1, cream)
		c.rect(x+4+i*4, y-20, 3, 5, v[(i+3)%6])
	}
	roof(c, x, y-40, 40, 8, 0x40a098, 0x287068)
	c.box(x+27, y-31, 7, 9, 0xf8d058)
	c.rect(x+30, y-29, 1, 5, 0xfff4c0)
	c.rect(x+37, y-33, 2, 28, ink)
}

func potions() image.Image {
	return frames(14, 26, func(c canvas, x, i int) {
		c.box(0, 14, 14, 8, woodL) // cart
		c.rect(1, 19, 12, 2, wood)
		for _, w := range []int{3, 10} {
			c.disc(w, 23, 2, 2, ink)
			c.Set(w, 23, hex(gold))
		}
		c.disc(7, 10, 5, 4, ink) // flask
		c.disc(7, 10, 4, 3, []uint32{0x58a890, 0x60e0a0, 0x90f0b0, 0x60e0a0, 0x90f0b0}[i])
		c.rect(5, 3, 5, 5, ink)
		c.rect(6, 4, 3, 5, 0xc8f0e8)
		c.rect(5, 9, 1, 2, cream)
		if i > 0 {
			for k := range 3 {
				t := (i + k) % 4
				c.rect(4+k*3-t%2, 5-t, 1+k%2, 1+k%2, 0xb0ffc8)
			}
		}
	})
}

// smoke rises from a chimney.
func smoke() image.Image {
	c := newCanvas(12*7, 10)
	for i := 1; i < 7; i++ { // the first frame is a cold chimney
		for k := range 2 {
			t := (i + k*3) % 6
			r := 1 + t/3
			c.rect(i*12+3+t-r, 8-t-r+1, 2*r+1, 2*r-1, []uint32{0xe8e4f0, 0xd0ccdc}[k])
			c.rect(i*12+4+t-r, 8-t-r, 2*r-1, 2*r+1, []uint32{0xe8e4f0, 0xd0ccdc}[k])
		}
	}
	return c
}

// bulbs chase around the marquee while the projectionist works.
func bulbs() image.Image {
	const w, h = 60, 18
	return frames(w, h, func(c canvas, x, i int) {
		n := 0
		put := func(px, py int) {
			v := uint32(0xf8f0c0)
			if i > 0 && (n+i)%2 == 0 {
				v = 0xe07028
			}
			c.rect(px, py, 2, 1, v)
			n++
		}
		for px := 3; px < w-3; px += 5 {
			put(px, 1)
		}
		for px := w - 7; px > 1; px -= 5 {
			put(px, h-2)
		}
	})
}

// tree sways a little in the wind.
func tree() image.Image {
	const w, h = 24, 32
	c := newCanvas(w*4, h)
	for i, lean := range []int{0, 1, 0, -1} {
		x := i*w + 11
		c.rect(x-3, 19, 6, 12, ink)
		c.rect(x-2, 19, 4, 11, woodD)
		c.rect(x-2, 19, 1, 11, 0x906038)
		y := 11
		c.disc(x+lean, y, 10, 10, ink)
		c.disc(x+lean, y, 9, 9, 0x2c6838)
		c.disc(x+lean-1, y-2, 7, 6, 0x408848)
		c.disc(x+lean-3, y-4, 3, 3, 0x68b060)
		for _, l := range [][2]int{{4, 3}, {-5, 4}, {1, 5}, {6, -2}} {
			c.rect(x+lean+l[0], y+l[1], 2, 1, 0x408848)
		}
	}
	return c
}

// pine is a second kind of tree.
func pine() image.Image {
	const w, h = 24, 32
	c := newCanvas(w*4, h)
	for i, lean := range []int{0, 1, 0, -1} {
		x := i*w + 11
		c.rect(x-2, 25, 5, 6, ink)
		c.rect(x-1, 25, 3, 5, woodD)
		for k, top := range []int{16, 9, 2} {
			for r := range 11 {
				half := (r+2)*(9-k)/11 + 1
				d := lean * k / 2
				c.rect(x-half+d, top+r, 2*half+1, 1, ink)
				if r < 10 {
					c.rect(x-half+1+d, top+r, 2*half-1, 1, 0x2c6050)
					c.rect(x-half+1+d, top+r, half, 1, 0x387860)
				}
			}
		}
		c.rect(x+lean, 2, 1, 2, 0x68a888)
	}
	return c
}
