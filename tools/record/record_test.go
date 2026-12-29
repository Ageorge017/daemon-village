package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every value here that begins with "zz" is private.
const (
	systems    = `{"items":[{"id":"zzsys1","name":"zzhost","host":"192.168.77.5","port":"45876","status":"up","updated":"2026-05-05 10:00:00.123Z","users":["zzuser"],"info":{"h":"zzhostname","k":"zzkernel","u":100,"cpu":1.50,"mp":20,"efs":{"zzshare":5}}}]}`
	containers = `{"items":[{"id":"zzcont1","system":"zzsys1","name":"zzapp","image":"zzregistry.lan/zzimage:1","status":"Up 2 hours (healthy)","health":2,"cpu":0.10,"memory":5,"net":0,"updatable":true,"updated":1777975200123,"ports":"10.77.0.9:8080","note":"zznote"}]}`
	details    = `{"Id":"zzlongid","Name":"/zzapp","State":{"Status":"running","ExitCode":0,"StartedAt":"2026-05-05T09:00:00.5Z","Error":"zzerror","Health":{"Status":"healthy","Log":[{"Output":"zzoutput"}]}},"RestartCount":1,
		"HostConfig":{"Memory":1024,"Binds":["/zzpath:/x"]},"Config":{"Hostname":"zzhostname","Env":["TOKEN=zztoken"],"Labels":{"zzlabel":"zzvalue","daemonvillage.home":"zzhome"}},"NetworkSettings":{"IPAddress":"10.77.0.9"}}`
	stats = `{"items":[{"id":"zzstat","created":"2026-05-05 09:59:00.000Z","stats":{"cpu":1,"d":10,"du":5,"efs":{"zzshare":{"d":100,"du":50,"n":"zzdevice"}},"ni":{"zzeth":[1,2]},"t":{"zzsensor":40}}}]}`
)

func hubWith(t *testing.T, change map[string]string) string {
	mux := http.NewServeMux()
	reply := func(method, path, body string) {
		if c, ok := change[path]; ok {
			body = c
		}
		mux.HandleFunc(method+" "+path, func(w http.ResponseWriter, r *http.Request) {
			if method == "GET" && r.Header.Get("Authorization") != "zzsession" {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte(body))
		})
	}
	info, _ := json.Marshal(map[string]string{"info": details})
	reply("POST", "/api/collections/users/auth-with-password", `{"token":"zzsession","record":{"email":"zzme@zzmail.test"}}`)
	reply("GET", "/api/beszel/info", `{"v":"0.21.2","key":"zzkey"}`)
	reply("GET", "/api/collections/systems/records", systems)
	reply("GET", "/api/collections/containers/records", containers)
	reply("GET", "/api/collections/system_details/records", `{"items":[{"id":"zzdet","system":"zzsys1","hostname":"zzhostname","memory":17179869184,"cpu":"zzchip"}]}`)
	reply("GET", "/api/beszel/containers/info", string(info))
	reply("GET", "/api/collections/system_stats/records", stats)
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s.URL
}

func try(t *testing.T, change map[string]string) (string, error) {
	dir := t.TempDir()
	env, out := filepath.Join(dir, "env"), filepath.Join(dir, "sub", "out.json")
	text := "# comment\nOTHER=zzother\nDAEMONVILLAGE_BESZEL_URL='" + hubWith(t, change) + "/'\nexport DAEMONVILLAGE_BESZEL_EMAIL=\"zzme@zzmail.test\"\nDAEMONVILLAGE_BESZEL_PASSWORD=zz$pass\n"
	if err := os.WriteFile(env, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	err := run(env, out)
	b, _ := os.ReadFile(out)
	return string(b), err
}

func TestNothingPrivateIsWritten(t *testing.T) {
	got, err := try(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"zz", "192.168", "10.77", "127.0.0.1", "45876", "TOKEN", "2026-05"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q is in the result:\n%s", bad, got)
		}
	}
	for _, want := range []string{`"cpu": 1.50`, `"system000000001"`, `"app-1"`, `"example/image-1:latest"`, `"disk-1"`, `"Up 2 hours (healthy)"`, `"2026-01-01 12:00:00.000Z"`, `"2026-01-01T11:00:00.377Z"`, `"memory": 17179869184`} {
		if !strings.Contains(got, want) {
			t.Errorf("%s is missing from:\n%s", want, got)
		}
	}
}

// Private text in a field that should hold something else stops the recording.
func TestSurprisesAreRefused(t *testing.T) {
	const c, s = "/api/collections/containers/records", "/api/collections/systems/records"
	for name, change := range map[string]map[string]string{
		"status":  {c: strings.Replace(containers, "Up 2 hours (healthy)", "Up on zzhost", 1)},
		"word":    {s: strings.Replace(systems, `"status":"up"`, `"status":"zzstate"`, 1)},
		"number":  {c: strings.Replace(containers, `"net":0`, `"net":"zznet"`, 1)},
		"time":    {s: strings.Replace(systems, "2026-05-05 10:00:00.123Z", "zztime", 1)},
		"version": {"/api/beszel/info": `{"v":"0.21.2-zzbuild"}`},
		"broken":  {c: `{"items": zzbroken`},
		// A host called like a harmless word of the result.
		"clash": {s: strings.Replace(systems, "zzhost", "healthy", 1)},
	} {
		got, err := try(t, change)
		if err == nil || got != "" || strings.Contains(err.Error(), "zz") {
			t.Errorf("%s: %v, wrote %q", name, err, got)
		}
	}
}
