// Command daemonvillage shows containers as villagers. It only ever observes.
package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"daemon-village/internal/activity"
	"daemon-village/internal/adapter"
	"daemon-village/internal/adapter/beszel"
	"daemon-village/internal/adapter/demo"
	"daemon-village/internal/adapter/docker"
	"daemon-village/internal/adapter/sabnzbd"
	"daemon-village/internal/errand"
	"daemon-village/internal/hooks"
	"daemon-village/internal/model"
	"daemon-village/internal/pack"
	"daemon-village/internal/plots"
	"daemon-village/internal/questlog"
	"daemon-village/internal/server"
	"daemon-village/internal/village"
	"daemon-village/mappings"
	"daemon-village/packs"
	"daemon-village/web"
)

// version is set when a release is built.
var version = "dev"

const pollEvery = 15 * time.Second

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	listen := flag.String("listen", "127.0.0.1:8390", "address to serve on; there is no login, so expose it with care")
	hooksAt := flag.String("hooks", "", "address for webhooks from apps, such as 0.0.0.0:8391 (default: off)")
	configPath := flag.String("config", "", "path to village.json (optional)")
	packDir := flag.String("pack", "", "asset pack folder (default: built in)")
	data := flag.String("data", "", "folder that keeps the quest log and who lives where (default: memory only)")
	dev := flag.Bool("dev", false, "show the control that forces villager states")
	source := flag.String("adapter", "demo", "where container data comes from: demo, beszel or docker")
	demoSize := flag.String("demo", "15", "containers in each demo system, such as 15 or 15,6")
	check := flag.Bool("check", false, "connect to Beszel, or to Docker with --adapter docker, print what is visible, and exit")
	checkPackDir := flag.String("check-pack", "", "check an asset pack folder, list every problem, and exit")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("Daemon Village", version)
		return nil
	}
	if *checkPackDir != "" {
		return checkPack(*checkPackDir, os.Stdout)
	}

	if *check {
		var from interface {
			Check(context.Context, io.Writer) error
		}
		var err error
		if *source == "docker" {
			from, err = dockerFromEnv()
		} else {
			from, err = beszelFromEnv()
		}
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return from.Check(ctx, os.Stdout)
	}
	var from adapter.Adapter
	switch *source {
	case "demo":
		var sizes []int
		for _, n := range strings.Split(*demoSize, ",") {
			size, err := strconv.Atoi(n)
			if err != nil || size < 1 || size > 500 {
				return fmt.Errorf("--demo: want numbers from 1 to 500, such as 15,6, not %q", *demoSize)
			}
			sizes = append(sizes, size)
		}
		from = demo.New(time.Now, sizes...)
	case "beszel":
		b, err := beszelFromEnv()
		if err != nil {
			return err
		}
		from = b
	case "docker":
		d, err := dockerFromEnv()
		if err != nil {
			return err
		}
		from = d
	default:
		return fmt.Errorf("unknown adapter %q: use demo, beszel or docker", *source)
	}

	p, err := loadPack(*packDir)
	if err != nil {
		return err
	}
	cfg := village.DefaultConfig()
	if *configPath != "" {
		b, err := os.ReadFile(*configPath)
		if err != nil {
			return err
		}
		if cfg, err = village.ParseConfig(b); err != nil {
			return err
		}
	}
	sources, err := hookSources(cfg, filepath.Dir(*configPath), os.Environ())
	if err != nil {
		return err
	}
	if *hooksAt == "" && len(sources) > 0 {
		log.Print("hooks: there are tokens for webhooks, but no --hooks address to receive them at")
	}
	if *hooksAt != "" && len(sources) == 0 {
		return errors.New("--hooks needs at least one source with a token; see docs/adapters.md")
	}
	if d, ok := from.(*demo.Adapter); ok && cfg.Landmarks == nil {
		cfg.Landmarks = d.Landmarks()
	}
	if err := cfg.CheckAgainst(p); err != nil {
		return err
	}
	dist, err := fs.Sub(web.FS, "dist")
	if err != nil {
		return err
	}
	if _, err := fs.Stat(dist, "index.html"); err != nil {
		return errors.New("browser files are missing from this build: use \"make build\"")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s := &server.Server{
		Adapter: from, Config: cfg, Pack: p, Web: dist, Dev: *dev, Now: time.Now,
		Log: questlog.Open(*data, p), Plots: plots.Open(*data), Build: buildID(dist, p),
	}

	s.Events = activity.Open(*data)
	s.Events.HideTitles = cfg.HideTitles
	apps := map[string]errand.App{}
	for _, x := range sources {
		a := cfg.Apps[x.Name]
		apps[x.Name] = errand.App{Name: cmp.Or(a.Mapping, x.Name), Cast: a.Cast}
	}
	s.Director = errand.NewDirector(cfg.Cast, apps, cfg.Errands, p.Errands)
	s.Director.Title = func(character string) string { return p.Characters[character].Title }

	if *source == "demo" {
		s.Downloader = from.(*demo.Adapter).Queue()
	} else if queue, err := sabnzbdFromEnv(); err != nil {
		return err
	} else if queue != nil {
		s.Downloader, s.DownloaderAt = queue, cfg.Apps[queue.Name()].Container
		if queue.Plain {
			log.Print("sabnzbd: the address uses http, so the API key crosses the network unencrypted")
		}
	}

	s.Poll(ctx)
	go s.Run(ctx, pollEvery)
	if app, ok := from.(activity.Source); ok {
		go func() {
			if err := app.Run(ctx, s.Happen); err != nil {
				log.Printf("%s: %v", app.Name(), err)
			}
		}()
	}
	acted := make(chan struct{})
	go func() {
		s.Direct(ctx)
		close(acted)
	}()

	srv := &http.Server{Addr: *listen, Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	servers := []*http.Server{srv}
	if *hooksAt != "" {
		in := hooks.New(sources, s.Happen, time.Now)
		servers = append(servers, &http.Server{
			Addr: *hooksAt, Handler: in.Handler(), MaxHeaderBytes: 16 << 10,
			ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second,
		})
		var names []string
		for _, x := range sources {
			names = append(names, x.Name)
		}
		log.Printf("hooks: listening at %s for %s", *hooksAt, strings.Join(names, ", "))
	}
	log.Printf("Daemon Village %s (%s data) is at http://%s", version, from.Name(), *listen)
	err = serve(ctx, servers)
	stop()
	<-acted // so that the last events reach the quest log
	return err
}

// serve runs until the context ends or one of the servers fails.
func serve(ctx context.Context, servers []*http.Server) error {
	failed := make(chan error, len(servers))
	for _, s := range servers {
		go func() {
			if err := s.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				failed <- fmt.Errorf("serve: %w", err)
			}
		}()
	}
	var err error
	select {
	case <-ctx.Done():
	case err = <-failed:
	}
	end, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, s := range servers {
		s.Shutdown(end)
	}
	return err
}

// hookSources finds the apps that may send webhooks: those in village.json and
// those with a token in the environment. Tokens never come from village.json.
func hookSources(cfg village.Config, configDir string, environ []string) ([]hooks.Source, error) {
	const before, after = "DAEMONVILLAGE_HOOK_", "_TOKEN"
	tokens := map[string]string{}
	for _, v := range environ {
		key, value, _ := strings.Cut(v, "=")
		name, ours := strings.CutPrefix(key, before)
		if !ours || value == "" {
			continue
		}
		name, inFile := strings.CutSuffix(name, "_FILE")
		name, ours = strings.CutSuffix(name, after)
		if !ours {
			return nil, fmt.Errorf("%s: want %s<SOURCE>%s, such as %sRADARR%s", key, before, after, before, after)
		}
		name = strings.ToLower(strings.ReplaceAll(name, "_", "-"))
		if inFile {
			if tokens[name] != "" {
				continue
			}
			b, err := os.ReadFile(value)
			if err != nil {
				return nil, err
			}
			value = strings.TrimSpace(string(b))
		}
		tokens[name] = value
	}
	names := map[string]bool{}
	for name := range tokens {
		names[name] = true
	}
	for name := range cfg.Apps {
		names[name] = true
	}
	var own fs.FS
	if cfg.Mappings != "" {
		dir := cfg.Mappings
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(configDir, dir)
		}
		root, err := os.OpenRoot(dir) // links may not lead out of it
		if err != nil {
			return nil, fmt.Errorf("config: mappings: %w", err)
		}
		defer root.Close()
		own = root.FS()
	}
	var out []hooks.Source
	for _, name := range slices.Sorted(maps.Keys(names)) {
		variable := before + strings.ToUpper(strings.ReplaceAll(name, "-", "_")) + after
		if len(tokens[name]) < hooks.MinToken {
			return nil, fmt.Errorf("the app %q needs a token of at least %d characters in %s; \"openssl rand -hex 32\" makes one", name, hooks.MinToken, variable)
		}
		a := cfg.Apps[name]
		m, err := hooks.LoadMapping(cmp.Or(a.Mapping, name), own, mappings.FS)
		if err != nil {
			return nil, fmt.Errorf("the app %q: %w", name, err)
		}
		out = append(out, hooks.Source{Name: name, Actor: cmp.Or(a.Container, name), Token: tokens[name], Mapping: m})
	}
	return out, nil
}

// buildID changes whenever the browser files or the asset pack do.
func buildID(dist fs.FS, p *pack.Pack) string {
	h := sha256.New()
	for _, name := range []string{"index.html", "main.js", "style.css"} {
		b, _ := fs.ReadFile(dist, name)
		h.Write(b)
	}
	manifest, _ := p.File("pack.json")
	h.Write(manifest)
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// beszelFromEnv reads credentials from the environment, never from flags or
// village.json, so they stay out of process lists and shared config.
func beszelFromEnv() (*beszel.Adapter, error) {
	const prefix = "DAEMONVILLAGE_BESZEL_"
	password := os.Getenv(prefix + "PASSWORD")
	if file := os.Getenv(prefix + "PASSWORD_FILE"); password == "" && file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		password = strings.TrimRight(string(b), "\r\n")
	}
	address, email := os.Getenv(prefix+"URL"), os.Getenv(prefix+"EMAIL")
	if address == "" || email == "" || password == "" {
		return nil, fmt.Errorf("beszel needs %[1]sURL, %[1]sEMAIL and %[1]sPASSWORD (or %[1]sPASSWORD_FILE)", prefix)
	}
	return beszel.New(address, email, password, time.Now)
}

// sabnzbdFromEnv returns nil if SABnzbd's queue is not to be read.
func sabnzbdFromEnv() (*sabnzbd.Reader, error) {
	const prefix = "DAEMONVILLAGE_SABNZBD_"
	key := os.Getenv(prefix + "API_KEY")
	if file := os.Getenv(prefix + "API_KEY_FILE"); key == "" && file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		key = strings.TrimSpace(string(b))
	}
	address := os.Getenv(prefix + "URL")
	if address == "" && key == "" {
		return nil, nil
	}
	if address == "" || key == "" {
		return nil, fmt.Errorf("reading SABnzbd's queue needs both %[1]sURL and %[1]sAPI_KEY (or %[1]sAPI_KEY_FILE)", prefix)
	}
	return sabnzbd.New(address, key)
}

func dockerFromEnv() (*docker.Adapter, error) {
	const prefix = "DAEMONVILLAGE_DOCKER_"
	address := os.Getenv(prefix + "HOST")
	if address == "" {
		return nil, errors.New("docker needs " + prefix + "HOST, such as tcp://docker-proxy:2375; see docs/docker.md")
	}
	return docker.New(address, os.Getenv(prefix+"NAME"), time.Now)
}

// checkPack is for pack authors: it lists every problem, then art that will
// fall back to another state.
func checkPack(dir string, w io.Writer) error {
	p, err := loadPack(dir)
	if err != nil {
		return fmt.Errorf("this pack has problems:\n%w", err)
	}
	fmt.Fprintf(w, "%s is valid: %d characters, %d homes, license %s\n", p.Name, len(p.Characters), len(p.Homes), p.License)
	states := []model.State{pack.Walk, model.StateBusy, model.StateHeavy, model.StateAsleep, model.StateSick, model.StateDizzy, model.StateFainting}
	for _, id := range slices.Sorted(maps.Keys(p.Characters)) {
		var missing []string
		for _, s := range states {
			if _, ok := p.Characters[id].Animations[s]; !ok {
				missing = append(missing, string(s))
			}
		}
		if len(missing) > 0 {
			fmt.Fprintf(w, "  %s has no art for %s; it will use another animation\n", id, strings.Join(missing, ", "))
		}
	}
	return nil
}

func loadPack(dir string) (*pack.Pack, error) {
	if dir == "" {
		fsys, err := fs.Sub(packs.FS, "default")
		if err != nil {
			return nil, err
		}
		return pack.Load(fsys)
	}
	// os.Root also stops symlinks that point outside the folder.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return pack.Load(root.FS())
}
