// Command art draws the project's original art and lettering.
//
//	go run ./tools/art packs/default packs/template web/static
package main

import (
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) != 4 {
		log.Fatal("usage: art <default pack> <template pack> <font folder>")
	}
	for name, img := range draw() {
		save(filepath.Join(os.Args[1], filepath.FromSlash(name)), img)
	}
	for name, img := range template() {
		save(filepath.Join(os.Args[2], name), img)
	}
	for name, data := range fonts() {
		if err := os.WriteFile(filepath.Join(os.Args[3], name), data, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// draw returns every image of the default pack by its path.
func draw() map[string]image.Image {
	out := map[string]image.Image{
		"land/ground.png":           groundTile(),
		"land/street.png":           street(),
		"land/lane.png":             lane(),
		"land/river.png":            river(),
		"land/bridge.png":           bridge(),
		"land/tree.png":             tree(),
		"land/pine.png":             pine(),
		"scenery/smoke.png":         smoke(),
		"scenery/marquee.png":       bulbs(),
		"scenery/charging-post.png": chargingPost(),
		"scenery/service-bell.png":  serviceBell(),
		"scenery/antenna.png":       antenna(),
		"scenery/map-board.png":     mapBoard(),
		"scenery/crate.png":         catCrate(),
		"scenery/crystal-ball.png":  crystalBall(),
		"scenery/ripples.png":       ripples(),
		"scenery/dirt-pile.png":     dirtPile(),
		"scenery/sentry-box.png":    sentryBox(),
		"scenery/signs.png":         signs(),
		"scenery/heart-monitor.png": heartMonitor(),
		"scenery/potions.png":       potions(),

		"landmarks/town-hall.png":         openAndDark(townHall),
		"landmarks/town-hall-lights.png":  lightsOf(townHallLights),
		"landmarks/lighthouse.png":        openAndDark(lighthouse),
		"landmarks/lighthouse-lights.png": lightsOf(lighthouseLights),
		"landmarks/warehouse.png":         openAndDark(warehouse),
		"landmarks/warehouse-lights.png":  lightsOf(warehouseLights),
		"landmarks/crates.png":            crateSteps(),
	}
	for name, h := range homes {
		out["homes/"+name+".png"] = homePicture(name, h)
		out["homes/"+name+"-lights.png"] = homeLights(h)
	}
	for name, f := range figures {
		out["characters/"+name+".png"] = f.sheet()
	}
	return out
}

func save(path string, img image.Image) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

func hex(v uint32) color.NRGBA {
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}
