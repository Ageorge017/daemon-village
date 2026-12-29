package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"daemon-village/internal/village"
)

func TestHookSources(t *testing.T) {
	token := strings.Repeat("a", 32)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "token"), []byte(token+"\n"), 0o600)
	os.Mkdir(filepath.Join(dir, "own"), 0o700)
	os.WriteFile(filepath.Join(dir, "own", "mine.json"), []byte(`{"format":1,"rules":[{"when":{"a":"b"},"event":"test"}]}`), 0o600)

	cfg := village.DefaultConfig()
	cfg.Mappings = "own"
	cfg.Apps = map[string]village.AppConfig{"radarr-4k": {Mapping: "radarr", Container: "films"}}
	got, err := hookSources(cfg, dir, []string{
		"PATH=/bin", "DAEMONVILLAGE_HOOK_RADARR_4K_TOKEN=" + token,
		"DAEMONVILLAGE_HOOK_MINE_TOKEN_FILE=" + filepath.Join(dir, "token"),
	})
	if err != nil || len(got) != 2 || got[0].Name != "mine" || got[0].Token != token || got[1].Actor != "films" {
		t.Fatalf("%+v %v", got, err)
	}

	for name, env := range map[string][]string{
		"no token":   nil,
		"short":      {"DAEMONVILLAGE_HOOK_RADARR_4K_TOKEN=short-secret"},
		"no mapping": {"DAEMONVILLAGE_HOOK_RADARR_4K_TOKEN=" + token, "DAEMONVILLAGE_HOOK_PLEX_TOKEN=" + token},
		"misspelt":   {"DAEMONVILLAGE_HOOK_RADARR=" + token},
	} {
		_, err := hookSources(cfg, dir, env)
		if err == nil || strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "short-secret") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got, err := hookSources(village.DefaultConfig(), "", nil); err != nil || got != nil {
		t.Errorf("without settings: %v %v", got, err)
	}
}
