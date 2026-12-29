package main

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"daemon-village/internal/activity"
	"daemon-village/internal/adapter/demo"
	"daemon-village/internal/errand"
	"daemon-village/internal/roles"
	"daemon-village/internal/village"
	"time"
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("../..", path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// keys lists the JSON names in a type and everything inside it.
func keys(t reflect.Type, out map[string]bool) {
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map:
		keys(t.Elem(), out)
	case reflect.Struct:
		for i := range t.NumField() {
			f := t.Field(i)
			if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" {
				out[name] = true
			}
			keys(f.Type, out)
		}
	}
}

func TestEverySettingIsDocumented(t *testing.T) {
	doc := read(t, "docs/configuration.md") + read(t, "docs/errands.md") + read(t, "docs/roles.md")
	want := map[string]bool{"daemonvillage.character": true, "daemonvillage.home": true, "daemonvillage.roles": true}
	keys(reflect.TypeFor[village.Config](), want)
	source := read(t, "cmd/daemonvillage/main.go")
	for _, m := range regexp.MustCompile(`flag\.\w+\("([\w-]+)"`).FindAllStringSubmatch(source, -1) {
		want["--"+m[1]] = true
	}
	// Each function names a prefix, then the ends of its variables.
	for _, part := range strings.Split(source, "const prefix = ")[1:] {
		prefix := strings.Split(part, `"`)[1]
		for _, m := range regexp.MustCompile(`Getenv\(prefix ?\+ ?"(\w+)"`).FindAllStringSubmatch(part, -1) {
			want[prefix+m[1]] = true
		}
	}
	p, err := loadPack("")
	if err != nil {
		t.Fatal(err)
	}
	for id := range p.Characters {
		want[id] = true
	}
	for id := range p.Homes {
		want[id] = true
	}
	for id := range p.Landmarks {
		want[id] = true
	}
	for _, r := range roles.All {
		want[string(r)] = true
	}
	for _, i := range errand.Items {
		want[i] = true
	}
	for _, e := range activity.Types {
		if !strings.Contains(read(t, "docs/adapters.md"), "`"+string(e)+"`") {
			t.Errorf("docs/adapters.md does not list %s", e)
		}
	}
	if len(want) < 70 {
		t.Fatalf("found only %d settings; is the search broken?", len(want))
	}
	for name := range want {
		if !strings.Contains(doc, "`"+name+"`") {
			t.Errorf("docs/configuration.md does not explain %s", name)
		}
	}
}

// Examples in the guides must be accepted by the program.
func TestExamplesWork(t *testing.T) {
	p, err := loadPack("")
	if err != nil {
		t.Fatal(err)
	}
	examples := []string{read(t, "village.example.json")}
	for _, file := range []string{"docs/using.md", "docs/landmarks.md", "docs/configuration.md", "docs/errands.md", "docs/roles.md"} {
		for _, block := range regexp.MustCompile(`(?m)(?:^    .*\n)+`).FindAllString(read(t, file), -1) {
			if b := strings.TrimSpace(block); regexp.MustCompile(`^"(landmarks|villagers|kiosk|apps|cast|errands)"`).MatchString(b) {
				examples = append(examples, "{"+b+"}")
			}
		}
	}
	if len(examples) != 10 {
		t.Errorf("found %d examples", len(examples))
	}
	for _, e := range examples {
		c, err := village.ParseConfig([]byte(e))
		if err == nil {
			err = c.CheckAgainst(p)
		}
		if err != nil {
			t.Errorf("%v in:\n%s", err, e)
		}
	}
	c := village.DefaultConfig()
	c.Landmarks = demo.New(time.Now, 15, 6).Landmarks()
	if err := c.CheckAgainst(p); err != nil {
		t.Error(err)
	}
}

func TestLinksLeadSomewhere(t *testing.T) {
	files := []string{"README.md", "TESTING.md", "CHANGELOG.md", "CONTRIBUTING.md", "SECURITY.md"}
	more, _ := filepath.Glob("../../docs/*.md")
	for _, f := range more {
		files = append(files, "docs/"+filepath.Base(f))
	}
	strip := regexp.MustCompile(`[^a-z0-9 _-]`)
	for _, file := range files {
		for _, m := range regexp.MustCompile(`\]\(([^)#]*)(?:#([^)]+))?\)`).FindAllStringSubmatch(read(t, file), -1) {
			if strings.Contains(m[1], "://") {
				continue
			}
			target := filepath.Join(filepath.Dir(file), m[1])
			if m[1] == "" {
				target = file
			}
			text := read(t, target)
			if m[2] == "" {
				continue
			}
			found := false
			for _, line := range strings.Split(text, "\n") {
				if h := strings.TrimLeft(line, "#"); h != line {
					slug := strings.ReplaceAll(strip.ReplaceAllString(strings.ToLower(strings.TrimSpace(h)), ""), " ", "-")
					found = found || slug == m[2]
				}
			}
			if !found {
				t.Errorf("%s links to %s#%s, which does not exist", file, target, m[2])
			}
		}
	}
}
