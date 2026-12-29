package pack

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

const defaultPack = "../../packs/default"

func TestDefaultPack(t *testing.T) {
	p, err := Load(os.DirFS(defaultPack))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.File("LICENSE"); ok {
		t.Error("serves a file the manifest does not name")
	}
	if _, ok := p.File("characters/owl.png"); !ok {
		t.Error("does not serve a named sheet")
	}
}

func TestTemplatePack(t *testing.T) {
	if _, err := Load(os.DirFS("../../packs/template")); err != nil {
		t.Fatal(err)
	}
}

func TestEveryProblemIsListed(t *testing.T) {
	_, err := Load(fstest.MapFS{"pack.json": {Data: []byte(`{"format": 3}`)}})
	for _, want := range []string{"format", "name", "license", "plot", "land.ground", "homes", "characters", "genericCharacters"} {
		if err == nil || !strings.Contains(err.Error(), "pack.json: "+want+": ") {
			t.Errorf("no word about %s in: %v", want, err)
		}
	}
}

func TestBadManifests(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(defaultPack, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	good := string(read("pack.json"))
	images, err := fs.Glob(os.DirFS(defaultPack), "*/*.png")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct{ name, old, new, want string }{
		{"wrong format", `"format": 2`, `"format": 3`, "format"},
		{"unknown key", `"format": 2`, `"format": 2, "script": "x.js"`, "script"},
		{"path escape", `"characters/puppy.png"`, `"../secret.png"`, "characters.puppy.sheet"},
		{"absolute path", `"characters/puppy.png"`, `"/etc/x.png"`, "characters.puppy.sheet"},
		{"not a png", `"characters/puppy.png"`, `"LICENSE"`, "characters.puppy.sheet"},
		{"missing image", `"characters/puppy.png"`, `"characters/ghost.png"`, "characters.puppy.sheet"},
		{"frame out of range", `[11, 12, 14]`, `[11, 12, 99]`, "animations.fainting.frames"},
		{"unknown state", `"asleep": {`, `"dancing": {`, "animations.dancing"},
		{"no idle", `"idle": {`, `"heavy": {`, "animations.idle"},
		{"unknown phrase", `"title": "Tunnel Warden",`, `"title": "Mole", "phrases": {"party": ["x"]},`, "characters.mole.phrases.party"},
		{"empty phrase", `"title": "Farmer",`, `"title": "Farmer", "phrases": {"woke": [" "]},`, "characters.farmer.phrases.woke"},
		{"anchor", `"anchor": [12, 23]`, `"anchor": [12, 24]`, "anchor"},
		{"unknown home", `"defaultHome": "cinema"`, `"defaultHome": "moon"`, "characters.projectionist.defaultHome"},
		{"plot size", `"plot": [80, 88]`, `"plot": [80, 20]`, "pack.json: plot"},
		{"picture size", `"plot": [80, 88]`, `"plot": [80, 90]`, "homes.pond.picture"},
		{"lights size", `"homes/pond-lights.png"`, `"land/tree.png"`, "homes.pond.lights"},
		{"no ground", `"ground": "land/ground.png"`, `"ground": ""`, "land.ground"},
		{"river frame", `"frames": [0, 1, 2, 3], "fps": 3`, `"frames": [9], "fps": 3`, "land.river.frames"},
		{"tree speed", `"frames": [0, 0, 1, 0, 3], "fps": 1`, `"frames": [0], "fps": 0`, "land.trees[1].fps"},
		{"point outside", `"work": [40, 32]`, `"work": [80, 32]`, "homes.watchtower.work"},
		{"wander outside", `[26, 32, 28, 1]`, `[26, 32, 80, 1]`, "homes.watchtower.wander"},
		{"tree outside", `[10, 60]`, `[10, 88]`, "homes.watchtower.trees[0]"},
		{"scenery outside", `"at": [10, 24]`, `"at": [90, 24]`, "homes.cinema.scenery[0].at"},
		{"scenery frame", `"frames": [0, 1, 2], "fps": 3`, `"frames": [0, 9], "fps": 3`, "homes.cinema.scenery[0].frames"},
		{"old format", `"format": 2`, `"format": 1`, "docs/asset-packs.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(good, tt.old) {
				t.Fatalf("test is out of date: %s not in pack.json", tt.old)
			}
			fsys := fstest.MapFS{"pack.json": {Data: []byte(strings.ReplaceAll(good, tt.old, tt.new))}}
			for _, f := range images {
				fsys[f] = &fstest.MapFile{Data: read(f)}
			}
			if _, err := Load(fsys); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want an error naming %s", err, tt.want)
			}
		})
	}
}

func TestSymlinkCannotLeavePack(t *testing.T) {
	outside, dir := t.TempDir(), t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(defaultPack)); err != nil {
		t.Fatal(err)
	}
	owl := filepath.Join(dir, "characters/owl.png")
	if err := os.Rename(owl, filepath.Join(outside, "owl.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "owl.png"), owl); err != nil {
		t.Skip(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var fsys fs.FS = root.FS()
	if _, err := Load(fsys); err == nil {
		t.Error("followed a symlink out of the pack")
	}
}
