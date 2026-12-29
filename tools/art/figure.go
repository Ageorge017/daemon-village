package main

import (
	"image"
	"strings"
)

// The finished characters are 24x24. Each is a few hand-drawn poses as text
// grids; blinking, breathing, swaying, falling and turning green are derived.

const size = 24

type pose [size][size]byte

// inks is the palette every finished character shares. Capitals are the shaded
// version of a colour: light comes from the top left. '.' is transparent.
var inks = map[byte]uint32{
	'k': 0x241c30, 'w': 0xf8f4e8, 'W': 0xc8c0c8,
	'b': 0xc88048, 'B': 0x985830, 'd': 0x683820, 'l': 0xf8dca8, 'L': 0xd8b080,
	'n': 0xa87850, 'N': 0x745038, 'o': 0xf0a030, 'O': 0xb87020,
	'r': 0xe04848, 'R': 0xa02c40, 'u': 0x4878d8, 'U': 0x304c98,
	'y': 0xf8d058, 'Y': 0xc89030, 'p': 0x8850b8, 'P': 0x5c3488, 'q': 0xb080e0,
	's': 0xf8c8a0, 'S': 0xd89878, 'm': 0xf090a0, 'h': 0x503048,
	'c': 0xa0f0f8, 'C': 0x50b0d0, 'x': 0xf03030,
	'g': 0xa8b4c8, 'G': 0x68748c, 'a': 0x505c78, 'A': 0x343c54,
	'e': 0x60b860, 'E': 0x388048, 't': 0x40b0a8, 'T': 0x287880,
	'j': 0xd0b070, 'J': 0x987840, 'f': 0xb87848, 'F': 0x8c5430,
	'z': 0x784830, 'Z': 0x4c2c24, 'K': 0x3c3048,
}

// figure is one character's hand-drawn poses.
type figure struct {
	// colors swaps letters for others, such as "3w4W", in every drawing. The
	// digits in person have no colour until a figure gives them one.
	colors string
	stand  string    // person if empty
	dress  []stamp   // laid over stand for every pose
	walk   [2]string // rows laid over stand, from the bottom up
	work   [4]stamp  // laid over stand, or over walk if running
	runs   bool      // moves its legs while it works
	asleep string    // optional; otherwise standing with closed eyes
	// eyes are the top left corners of the 2x2 eyes in stand, and lids the
	// colour that covers them.
	eyes [][2]int
	lids byte
	// neck is the last row that moves when it breathes.
	neck int
	// upturned falls on its back like an animal instead of sideways.
	upturned bool
}

// stamp draws rows of text at a position. '.' keeps what is there and '_'
// clears it.
type stamp struct {
	x, y int
	rows string
}

// ready fills in what the people share and applies the colours.
func (f figure) ready() figure {
	if f.stand == "" {
		f.stand, f.neck = person, 13
		f.eyes = [][2]int{{9, 9}, {13, 9}}
		if f.lids == 0 {
			f.lids = 's'
		}
		if f.walk[0] == "" {
			f.walk = personWalk
		}
	}
	var pairs []string
	for i := 0; i+1 < len(f.colors); i += 2 {
		pairs = append(pairs, f.colors[i:i+1], f.colors[i+1:i+2])
	}
	swap := strings.NewReplacer(pairs...).Replace
	f.stand, f.asleep = swap(f.stand), swap(f.asleep)
	f.walk = [2]string{swap(f.walk[0]), swap(f.walk[1])}
	f.dress = append([]stamp(nil), f.dress...)
	for i := range f.dress {
		f.dress[i].rows = swap(f.dress[i].rows)
	}
	for i := range f.work {
		f.work[i].rows = swap(f.work[i].rows)
	}
	return f
}

// standing is the main pose, dressed. Call ready first.
func (f figure) standing() pose {
	p := read(f.stand)
	for _, d := range f.dress {
		p.put(d)
	}
	return p
}

func read(s string) (p pose) {
	for y := range p {
		for x := range p[y] {
			p[y][x] = '.'
		}
	}
	for y, row := range strings.Split(strings.Trim(s, "\n"), "\n") {
		for x := range len(row) {
			if y < size && x < size {
				p[y][x] = row[x]
			}
		}
	}
	return p
}

func (p *pose) put(s stamp) {
	if s.rows == "" {
		return
	}
	for dy, row := range strings.Split(strings.Trim(s.rows, "\n"), "\n") {
		for dx := range len(row) {
			x, y := s.x+dx, s.y+dy
			if row[dx] == '.' || x < 0 || y < 0 || x >= size || y >= size {
				continue
			}
			p[y][x] = row[dx]
			if row[dx] == '_' {
				p[y][x] = '.'
			}
		}
	}
}

// shift moves rows from..to by dx, dy. Rows it uncovers keep their old pixels,
// which hides the seam at the neck.
func (p pose) shift(from, to, dx, dy int) pose {
	out := p
	for y := from; y <= to; y++ {
		for x := range out[y] {
			out[y][x] = '.'
		}
	}
	if dy > 0 && to+dy < size {
		for y := to + 1; y <= to+dy; y++ {
			for x := range out[y] {
				out[y][x] = '.'
			}
		}
	}
	for y := from; y <= to; y++ {
		for x := range p[y] {
			if nx, ny := x+dx, y+dy; nx >= 0 && ny >= 0 && nx < size && ny < size {
				out[ny][nx] = p[y][x]
			}
		}
	}
	return out
}

func (f figure) closed(p pose) pose {
	for _, e := range f.eyes {
		p.put(stamp{e[0], e[1], strings.Repeat(string(f.lids), 2) + "\nkk"})
	}
	return p
}

func (f figure) crossed(p pose) pose {
	rows := "x-x\n-x-\nx-x"
	if f.lids == 's' || f.lids == 'f' {
		// On a face, dark crosses read better than red, without the blush.
		rows = "k-k\n-k-\nk-k"
		for y := range 13 {
			for x := range p[y] {
				if p[y][x] == 'm' {
					p[y][x] = f.lids
				}
			}
		}
	}
	for i, e := range f.eyes {
		if len(f.eyes) == 2 && f.eyes[1][0]-f.eyes[0][0] < 6 {
			e[0] += 2*i - 1 // apart, or two crosses would join up
		}
		p.put(stamp{e[0] - 1, e[1] - 1, strings.ReplaceAll(rows, "-", string(f.lids))})
	}
	return p
}

// settle drops a pose so its lowest pixel rests on the ground row.
func (p pose) settle() pose {
	for y := size - 1; y >= 0; y-- {
		if strings.Trim(string(p[y][:]), ".") != "" {
			return p.shift(0, y, 0, size-2-y)
		}
	}
	return p
}

func (p pose) fall(upturned bool) (out pose) {
	for y := range out {
		for x := range out[y] {
			if upturned {
				out[y][x] = p[size-1-y][x]
			} else {
				out[y][x] = p[x][size-1-y]
			}
		}
	}
	return out.settle()
}

func (p pose) tilt(dir int) (out pose) {
	for y := range out {
		for x := range out[y] {
			out[y][x] = '.'
			if from := x - dir*((size-1-y)/6); from >= 0 && from < size {
				out[y][x] = p[y][from]
			}
		}
	}
	return out
}

// Frame numbers in every sheet. packs/default/pack.json refers to them:
//
//	0 stand  1 breathe  2 blink  3-4 walk  5-8 work  9-10 asleep
//	11 hurt  12-13 sway  14 fallen  15-16 sick
func (f figure) sheet() image.Image {
	f = f.ready()
	stand := f.standing()
	breathe := stand.shift(0, f.neck, 0, 1)
	var walk [2]pose
	for i := range walk {
		// The feet are drawn anew. The body rises a pixel with each step, unless
		// a tall hat has no room for it.
		legs := strings.Trim(f.walk[i], "\n")
		top := size - 1 - (strings.Count(legs, "\n") + 1)
		walk[i] = stand
		if row := stand[0]; strings.Trim(string(row[:])+string(stand[1][:]), ".") == "" {
			walk[i] = stand.shift(1, top-1, 0, -1)
		}
		for x := range size {
			walk[i][top-1][x] = stand[top-1][x]
			for y := top; y < size; y++ {
				walk[i][y][x] = '.'
			}
		}
		walk[i].put(stamp{0, top, legs})
	}
	frames := []pose{stand, breathe, f.closed(stand), walk[0], walk[1]}
	for i, w := range f.work {
		p := stand
		if f.runs {
			p = walk[i%2]
		}
		p.put(w)
		frames = append(frames, p)
	}
	sleep := f.closed(stand)
	if f.asleep != "" {
		sleep = read(f.asleep)
	}
	sleep2 := sleep.shift(0, f.neck, 0, 1)
	hurt := f.crossed(stand)
	firstSick := len(frames) + 6
	frames = append(frames, sleep, sleep2,
		hurt, hurt.tilt(-1), hurt.tilt(1), hurt.fall(f.upturned),
		f.closed(stand), f.closed(stand).shift(0, f.neck, 0, 1))

	img := image.NewNRGBA(image.Rect(0, 0, size*len(frames), size))
	for i := range frames {
		g := &frames[i]
		for y := range g {
			for x := range g[y] {
				if v, ok := inks[g[y][x]]; ok {
					if i >= firstSick && g[y][x] != 'k' {
						v = queasy(v)
					}
					img.Set(i*size+x, y, hex(v))
				} else if g.edge(x, y) {
					img.Set(i*size+x, y, hex(inks['k']))
				}
			}
		}
	}
	return img
}

// edge is true for empty pixels that touch the figure: they get the outline.
func (p *pose) edge(x, y int) bool {
	for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		nx, ny := x+d[0], y+d[1]
		if nx >= 0 && ny >= 0 && nx < size && ny < size && p[ny][nx] != '.' {
			return true
		}
	}
	return false
}

// queasy mixes a colour halfway to green.
func queasy(v uint32) uint32 {
	const green = 0x70b840
	mix := func(shift uint) uint32 { return ((v>>shift&255 + green>>shift&255) / 2) << shift }
	return mix(16) | mix(8) | mix(0)
}
