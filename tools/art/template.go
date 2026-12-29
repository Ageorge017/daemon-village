package main

import "image"

// The template pack is the smallest useful pack: one house, some grass and one round
// villager with four frames (stand, squash, asleep, knocked out).
func template() map[string]image.Image {
	c := newCanvas(16*4, 16)
	for i := range 4 {
		x, top := i*16+8, []int{3, 5, 8, 9}[i]
		c.rect(x-6, top, 12, 15-top, ink)
		c.rect(x-5, top-1, 10, 1, ink)
		c.rect(x-5, top, 10, 14-top, 0x58a8d8)
		c.rect(x-4, top+1, 3, 1, 0xa8d8f0)
		for _, ex := range []int{x - 3, x + 2} {
			switch i {
			case 2:
				c.rect(ex-1, top+3, 3, 1, ink)
			case 3:
				c.rect(ex-1, top+1, 3, 3, 0xf03030)
				c.rect(ex, top+1, 1, 1, 0x58a8d8)
				c.rect(ex, top+3, 1, 1, 0x58a8d8)
			default:
				c.rect(ex, top+3, 2, 3, ink)
			}
		}
	}
	house := newCanvas(48, 64)
	house.box(6, 18, 36, 26, 0xf0e0c0)
	roof(house, 2, 8, 44, 14, 0xc84840, 0x983038)
	door(house, 17, 26, 18)
	return map[string]image.Image{"blob.png": c, "house.png": house, "grass.png": groundTile()}
}
