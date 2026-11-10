package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kurtpan666/cclan/internal/clan"
	"github.com/kurtpan666/cclan/internal/ui"
)

const testKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDqU/30+TJiydSPzhelWbbqRx3Kawfs866c9xv4q7lTQ bob@example"

// env is one test's world: a copy of the example federation, a recording
// runner instead of clan, a fixed date and canned HTTP answers.
type env struct {
	t      *testing.T
	dir    string
	home   string
	runner *clan.Recorder
	http   map[string]*http.Response
	sent   []*http.Request
	now    time.Time
	stdin  string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	if err := copyDir("../../examples/zuzalu", dir); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".ssh", "id_ed25519.pub"), []byte(testKey+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &env{
		t: t, dir: dir, home: home,
		runner: &clan.Recorder{Outputs: map[string]string{}, Fail: map[string]error{}, Missing: map[string]bool{}},
		http:   map[string]*http.Response{},
		now:    time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC),
	}
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func (e *env) run(args ...string) (string, string, int) {
	e.t.Helper()
	var out, errb bytes.Buffer
	c := &Ctx{
		UI:     &ui.UI{Out: &out, Err: &errb},
		Stdin:  strings.NewReader(e.stdin),
		Dir:    e.dir,
		Now:    e.now,
		Runner: e.runner,
		HTTP: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			key := r.Method + " " + r.URL.Host + r.URL.Path
			e.sent = append(e.sent, r)
			if resp, ok := e.http[key]; ok {
				return resp, nil
			}
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: os.ErrDeadlineExceeded}
		})},
		Resolver: net.DefaultResolver,
		Home:     e.home,
		User:     "bob",
		Context:  context.Background(),
	}
	code := run(c, args)
	return out.String(), errb.String(), code
}

func respond(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}
}

func mustContain(t *testing.T, s string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(s, p) {
			t.Fatalf("output lacks %q:\n%s", p, s)
		}
	}
}

func TestHome(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run()
	if code != 0 || !strings.Contains(out, "cclan\n=====\n") {
		t.Fatalf("code %d, out:\n%s", code, out)
	}
	mustContain(t, out, "DESCRIPTION", "COMMANDS", "SEE ALSO", "NOTICE:", "city new {name}", "city found {name}", "node import {node}", "peer add {url}", "audit [node...]")
	if _, errOut, code := e.run("bogus"); code != 2 || !strings.Contains(errOut, `unknown command "bogus"`) {
		t.Fatalf("bogus: %d %s", code, errOut)
	}
	if _, errOut, code := e.run("city", "ls", "--write"); code != 2 || !strings.Contains(errOut, "--write has no effect") {
		t.Fatalf("--write on a read command: %d %s", code, errOut)
	}
}

func TestCityLsAndShow(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run("city", "ls")
	if code != 0 {
		t.Fatal(out)
	}
	mustContain(t, out, "chiangmai   live      own node", "tokyo       ready     node sg1", "montenegro  archived")
	out, _, _ = e.run("city", "show", "tokyo")
	mustContain(t, out, "https://tokyo.zuzalu.ink", "zuzalu-sg1", "@zutokyo",
		"founder:  Embassy › Found a city", "founder:  Embassy › Council › Foundations › Server › Add https://tokyo.zuzalu.ink",
		"cclan city found tokyo --write")
	// tokyo chose garden on a shared node that is no city's home.
	_, errOut, _ := e.run("city", "show", "tokyo")
	mustContain(t, errOut, "warn: (tokyo) has garden, but the shared node sg1 has no home city", "set nodes.sg1.home")
	out, _, _ = e.run("city", "show", "tokyo", "--json")
	if strings.Contains(out, "@zutokyo") || !strings.Contains(out, `"stage": "ready"`) {
		t.Fatalf("json is the registry entry:\n%s", out)
	}
}

func TestCheckGenPlan(t *testing.T) {
	e := newEnv(t)
	if out, errOut, code := e.run("check"); code != 0 {
		t.Fatalf("check: %s %s", out, errOut)
	}
	out, _, _ := e.run("check", "--json")
	var res struct {
		OK       bool     `json:"ok"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || !res.OK || len(res.Warnings) != 2 {
		t.Fatalf("check --json: %v %s", err, out)
	}
	// One more alias for tokyo: Caddy on the shared node changes, and the
	// portal's registry; nothing else.
	p := filepath.Join(e.dir, "cities", "tokyo.toml")
	data, _ := os.ReadFile(p)
	data = []byte(strings.Replace(string(data), "kind = \"permanent\"", "aliases = [\"zutokyo.jp\"]\nkind = \"permanent\"", 1))
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, errOut, code := e.run("check"); code != 1 || !strings.Contains(errOut, "out of date") {
		t.Fatalf("check stale: %d %s", code, errOut)
	}
	out, _, _ = e.run("plan", "--json")
	var plan struct {
		Deploy []string `json:"deploy"`
	}
	if err := json.Unmarshal([]byte(out), &plan); err != nil {
		t.Fatal(err)
	}
	if strings.Join(plan.Deploy, " ") != "zuzalu-hub zuzalu-sg1" {
		t.Fatalf("deploy = %v", plan.Deploy)
	}
	// A city's plan covers its node and the portal, whose registry lists it.
	out, _, _ = e.run("plan", "tokyo")
	mustContain(t, out, "cclan-sibian", "zuzalu-portal", "(zuzalu-hub) is updated too", "clan machines update zuzalu-hub zuzalu-sg1")
	if out, _, code := e.run("gen", "--write"); code != 0 || !strings.Contains(out, "written") {
		t.Fatal(out)
	}
	if _, _, code := e.run("check"); code != 0 {
		t.Fatal("check after gen")
	}
}

func TestCityNew(t *testing.T) {
	e := newEnv(t)
	out, errOut, code := e.run("city", "new", "berlin", "--name", "Zuzalu Berlin", "--apps", "+sola,-tape", "--founder", strings.Repeat("ab", 32), "--write")
	if code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	mustContain(t, out, "placed on sg1", "cities/berlin.toml", "stage ready, on node sg1", "https://berlin.zuzalu.ink")
	data, _ := os.ReadFile(filepath.Join(e.dir, "cities", "berlin.toml"))
	mustContain(t, string(data), `plan = "custom"`, `"sola"`, `node = "sg1"`, `founders = ["abab`)
	if strings.Contains(string(data), `"tape"`) {
		t.Fatalf("tape was dropped:\n%s", data)
	}

	// A zuzalu.ink order from stdin.
	e2 := newEnv(t)
	order := `{"id":"o_1","name":"Zuzalu Seoul","sub":"seoul","about":"x","lang":"ko","plan":"minimal","apps":["garden","events","friends"],"hosting":"shared","region":"sg","founder":"","later":true,"contact":"a@b.c","note":"n"}`
	out, errOut, code = e2.runIn(order, "city", "new", "--from", "-", "--write")
	if code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	data, _ = os.ReadFile(filepath.Join(e2.dir, "cities", "seoul.toml"))
	mustContain(t, string(data), `display = "Zuzalu Seoul"`, `lang = "ko"`, `plan = "minimal"`, `order = "o_1"`, `contact = "a@b.c"`, `# founders = [`)

	// An order that names a plan but no apps gets the plan's apps.
	order = `{"id":"o_2","name":"Zuzalu Taipei","sub":"taipei","plan":"village","apps":[],"hosting":"shared","region":"sg"}`
	if out, errOut, code := e2.runIn(order, "city", "new", "--from", "-", "--apps", "-aide", "--write"); code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	data, _ = os.ReadFile(filepath.Join(e2.dir, "cities", "taipei.toml"))
	mustContain(t, string(data), `plan = "custom"`, `"sola"`, `"local"`)
	if strings.Contains(string(data), `"aide"`) || strings.Contains(string(data), "apps = []") {
		t.Fatalf("village minus aide:\n%s", data)
	}

	// A dedicated city.
	out, errOut, code = e.run("city", "new", "zurich", "--dedicated", "--host", "192.0.2.77", "--domain", "zu.ch", "--write")
	if code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	if _, errOut, code := e.run("check"); code != 1 || !strings.Contains(errOut, "out of date") {
		t.Fatalf("the new cities need a gen: %d %s", code, errOut)
	}
	out, _, _ = e.run("node", "show", "zurich")
	mustContain(t, out, "dedicated to (zurich)", "zu.ch/log", "pending")

	if _, errOut, code := e.run("city", "new", "x"); code != 1 || !strings.Contains(errOut, "not a valid city name") {
		t.Fatalf("short name: %d %s", code, errOut)
	}
	if _, errOut, code := e.run("city", "new", "paris", "--region", "eu"); code != 1 || !strings.Contains(errOut, "no shared node with room in region (eu)") {
		t.Fatalf("no node in region: %d %s", code, errOut)
	}
	if _, errOut, code := e.run("city", "new", "paris", "--host", "192.0.2.1"); code != 1 || !strings.Contains(errOut, "--host is for a dedicated city") {
		t.Fatalf("host on shared: %d %s", code, errOut)
	}
}

func (e *env) runIn(stdin string, args ...string) (string, string, int) {
	e.stdin = stdin
	defer func() { e.stdin = "" }()
	return e.run(args...)
}

func TestFounderAndFound(t *testing.T) {
	e := newEnv(t)
	id := strings.Repeat("cd", 32)
	out, errOut, code := e.run("city", "founder", "lanna", id, "--write")
	if code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	data, _ := os.ReadFile(filepath.Join(e.dir, "cities", "lanna.toml"))
	mustContain(t, string(data), `founders = ["`+id+`"]`)

	// The door does not know the city yet; the node lists it over ssh.
	city := strings.Repeat("ef", 32)
	e.runner.Outputs["ssh root@203.0.113.20 sibian-cities"] = `{"id":"` + strings.Repeat("11", 32) + `","founder":"` + strings.Repeat("99", 32) + `"}` + "\n" +
		`{"id":"` + city + `","founder":"` + id + `","name":"Lanna"}` + "\n"
	out, errOut, code = e.run("city", "found", "lanna", "--write")
	if code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	mustContain(t, out, "city number from ssh root@203.0.113.20 sibian-cities", "city number efefefefefefefef… recorded")
	data, _ = os.ReadFile(filepath.Join(e.dir, "cities", "lanna.toml"))
	mustContain(t, string(data), `id = "`+city+`"`)

	// The door answers once the founder set the city's server.
	door := strings.Repeat("ab", 32)
	e.http["GET tokyo.zuzalu.ink/hub/_door"] = respond(200, `{"here":{"id":"`+door+`","name":"Zuzalu Tokyo"}}`)
	out, _, code = e.run("city", "found", "tokyo")
	if code != 0 {
		t.Fatal(out)
	}
	mustContain(t, out, "city number from https://tokyo.zuzalu.ink/hub/_door", `would set id = "`+door+`"`, "NOTICE:")
}

func TestUp(t *testing.T) {
	e := newEnv(t)
	out, errOut, code := e.run("up", "tokyo", "--write")
	if code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	// tokyo lives on sg1; the hub's portal publishes its stage.
	want := []string{
		"git -C " + e.dir + " rev-list --count 'HEAD..@{u}'",
		"clan vars generate zuzalu-hub zuzalu-sg1",
		"clan machines update zuzalu-hub zuzalu-sg1",
	}
	if strings.Join(e.runner.Ran, "\n") != strings.Join(want, "\n") {
		t.Fatalf("ran:\n%s", strings.Join(e.runner.Ran, "\n"))
	}
	mustContain(t, out, "cclan gen --write", "# => https://tokyo.zuzalu.ink", "(tokyo) waits for its founder")

	// Someone deployed from a newer checkout: stop.
	e.runner.Outputs["git -C "+e.dir+" rev-list --count 'HEAD..@{u}'"] = "2\n"
	if _, errOut, code := e.run("up", "--write"); code != 1 || !strings.Contains(errOut, "2 commit(s) behind its upstream") {
		t.Fatalf("behind: %d %s", code, errOut)
	}
}

func TestUpRespectsLifecycle(t *testing.T) {
	e := newEnv(t)
	if _, errOut, code := e.run("up", "lanna", "--now", "2027-04-01"); code != 1 || !strings.Contains(errOut, "cclan sunset lanna --write") {
		t.Fatalf("closed popup: %d %s", code, errOut)
	}
	out, _, _ := e.run("up", "montenegro")
	mustContain(t, out, "(montenegro) is archived")
}

func TestSunset(t *testing.T) {
	e := newEnv(t)
	if _, errOut, code := e.run("sunset", "lanna"); code != 1 || !strings.Contains(errOut, "pass --force to archive it early") {
		t.Fatalf("early: %d %s", code, errOut)
	}
	out, errOut, code := e.run("sunset", "lanna", "--now", "2027-04-01", "--write")
	if code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	mustContain(t, out, "clan backups create zuzalu-sg1", "cclan up commons --write", "(lanna) archived")
	data, _ := os.ReadFile(filepath.Join(e.dir, "cities", "lanna.toml"))
	mustContain(t, string(data), `status = "archived"`)
	out, _, _ = e.run("sunset", "chiangmai", "--force")
	mustContain(t, out, "clan backups create chiangmai-node", "cclan up --write", "stop cosigning its log")
	reg, _ := os.ReadFile(filepath.Join(e.dir, "cclan", "clan.json"))
	if strings.Contains(string(reg), `"lanna.zuzalu.ink"`) && strings.Contains(string(reg), `"hosts"`) {
		var doc map[string]any
		_ = json.Unmarshal(reg, &doc)
		hosts := obj(doc, "inventory", "instances", "cclan-sibian", "roles", "node", "machines", "zuzalu-sg1", "settings")["hosts"]
		if strings.Contains(fmt.Sprint(hosts), "lanna") {
			t.Fatalf("archived city still on the node: %v", hosts)
		}
	}
}

func TestSSH(t *testing.T) {
	e := newEnv(t)
	for _, a := range []string{"chiangmai", "tokyo", "commons/hub"} {
		if _, errOut, code := e.run("ssh", a); code != 0 {
			t.Fatalf("ssh %s: %s", a, errOut)
		}
	}
	want := "clan ssh chiangmai-node\nclan ssh zuzalu-sg1\nclan ssh zuzalu-hub"
	if strings.Join(e.runner.Ran, "\n") != want {
		t.Fatalf("ran: %v", e.runner.Ran)
	}
}

func TestStatus(t *testing.T) {
	e := newEnv(t)
	node := `{"code":"2d6d449dd95897ea","up":3600,"keep":true,"verify":true,"log":{"size":10,"witnesses":2}}`
	e.http["GET sg1.zuzalu.ink/_node"] = respond(200, node)
	e.http["GET zuchiangmai.com/_node"] = respond(200, node)
	e.http["GET zuchiangmai.com/log/key"] = respond(200, `{"vkey":"sibian-os.exe.xyz/log+23943add+AUMdJfrs5G2XxTAeh5Ndz2QR/6r+kSuYxJF9pARbuN6j"}`)
	e.http["GET localfirst-city.exe.xyz/_node"] = respond(200, node)
	e.http["GET zuchiangmai.com/hub/_door"] = respond(200, `{"here":null,"home":{"id":"a53344a58e416ba9439fb91f91b3e548f76f837b2e890c38fff35958273626c3"}}`)
	e.http["GET pol.4seas.xyz/hub/_door"] = respond(200, `{"here":{"id":"a53344a58e416ba9439fb91f91b3e548f76f837b2e890c38fff35958273626c3"}}`)
	e.http["GET chiangmai.zuzalu.ink/hub/_door"] = respond(200, `{"here":{"id":"`+strings.Repeat("00", 32)+`"}}`)
	e.http["GET tokyo.zuzalu.ink/hub/_door"] = respond(200, `{"here":null}`)
	e.http["GET lanna.zuzalu.ink/hub/_door"] = respond(200, `{"here":null}`)
	e.http["GET zuzalu.ink/.well-known/cclan/registry.json"] = respond(200, `{}`)
	// sg1's latest checkpoint carries chiangmai's cosignature; chiangmai's none.
	note := "sg1.zuzalu.ink/log\n10\nAAAA\n\n— sg1.zuzalu.ink/log AbCd\n"
	e.http["GET sg1.zuzalu.ink/log/checkpoint"] = respond(200, note+"— sibian-os.exe.xyz/witness EfGh\n")
	e.http["GET zuchiangmai.com/log/checkpoint"] = respond(200, "sibian-os.exe.xyz/log\n10\nAAAA\n\n— sibian-os.exe.xyz/log AbCd\n")
	out, errOut, code := e.run("status")
	if code != 1 || !strings.Contains(errOut, "1 of 9 checks failing") {
		t.Fatalf("status: %d %s %s", code, out, errOut)
	}
	mustContain(t, out, "live", "city a53344a58e416ba9", "answers as 0000000000000000, recorded a53344a58e416ba9", "not founded yet",
		"witnesses 2/2, cosigned 1/1", "witnesses 2/2, cosigned 0/1")
	if got := cosignatures(note + "— a/witness x\n— a/witness y\n— b/witness z\n"); got != 2 {
		t.Fatalf("cosignatures = %d, want 2 distinct witnesses", got)
	}
}

func TestNodeImport(t *testing.T) {
	e := newEnv(t)
	// A log.json written by nix/sibian/logkey.py; its vkeys are what
	// server/tlog.py derives from it.
	logJSON := `{"origin": "sibian-os.exe.xyz/log", "key": "vibE6GAvD/VxK8kGXK4zuOcyQtRYEpR4hBJIUeHibEQ=", "witness_key": "4Yd+jG4LTWY8HtUZVBAclMalhKxa1HoalE82j+NMH4c="}`
	sg1 := `{"origin": "sg1.zuzalu.ink/log", "key": "vibE6GAvD/VxK8kGXK4zuOcyQtRYEpR4hBJIUeHibEQ=", "witness_key": "4Yd+jG4LTWY8HtUZVBAclMalhKxa1HoalE82j+NMH4c="}`
	k, err := vkeysOf([]byte(sg1))
	if err != nil {
		t.Fatal(err)
	}
	if k.log != "sg1.zuzalu.ink/log+10504e96+AcQYNX99XoetdiIw5RRufdiLxTa50r7owq1iD7jQWcKQ" || k.witness != "sg1.zuzalu.ink/witness+b447c261+BMXPMZio3jVVToOnXcr2Pzr/aOZKP7ErDkFI1+MVmCwa" {
		t.Fatalf("vkeys differ from server/tlog.py: %+v", k)
	}
	e.runner.Outputs["ssh sibian-os.exe.xyz 'cat ~/hub-data/tlog/log.json'"] = logJSON
	out, errOut, code := e.run("node", "import", "chiangmai")
	if code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	mustContain(t, out, "vars set chiangmai-node sibian-log/log.json", "systemctl stop sibian", "tar -C ~/hub-data -cf - .", "NOTICE:")
	// An old log with another origin cannot be adopted under this one.
	e.runner.Outputs["ssh sibian-os.exe.xyz 'cat ~/hub-data/tlog/log.json'"] = sg1
	if _, errOut, code := e.run("node", "import", "chiangmai"); code != 1 || !strings.Contains(errOut, `set log_origin = "sg1.zuzalu.ink/log"`) {
		t.Fatalf("origin: %d %s", code, errOut)
	}
}

func TestPeerAdd(t *testing.T) {
	e := newEnv(t)
	e.http["GET p.example/log/key"] = respond(200, `{"origin":"p.example/log","vkey":"p.example/log+0a0b0c0d+AQID","witness":{"vkey":"p.example/witness+01020304+BAUG"}}`)
	out, errOut, code := e.run("peer", "add", "p.example", "--write")
	if code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	mustContain(t, out, `{"origin": "sg1.zuzalu.ink/log"`, "peer written")
	data, _ := os.ReadFile(filepath.Join(e.dir, "cclan.toml"))
	mustContain(t, string(data), "[peers.p-example]", `log = "p.example/log+0a0b0c0d+AQID"`)
}

func TestInit(t *testing.T) {
	e := newEnv(t)
	e.dir = t.TempDir()
	out, _, code := e.run("init", "fed", "--domain", "zu.example", "--sibian", "git+file:///src/sibian-os", "--write")
	if code != 0 {
		t.Fatal(out)
	}
	root := filepath.Join(e.dir, "fed")
	data, err := os.ReadFile(filepath.Join(root, "cclan.toml"))
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, string(data), `name = "fed"`, `display = "fed"`, `domain = "zu.example"`, `name = "bob"`, testKey)
	flake, _ := os.ReadFile(filepath.Join(root, "flake.nix"))
	mustContain(t, string(flake), `sibian-os.url = "git+file:///src/sibian-os";`)
	e.dir = root
	if out, errOut, code := e.run("check"); code != 0 {
		t.Fatalf("check after init: %s %s", out, errOut)
	}
	if _, errOut, code := e.run("init", "--domain", "x.example", "--write"); code != 1 || !strings.Contains(errOut, "already has a cclan.toml") {
		t.Fatalf("re-init: %d %s", code, errOut)
	}
}

func TestDoctor(t *testing.T) {
	e := newEnv(t)
	e.runner.Outputs["nix --version"] = "nix (Nix) 2.34.6\n"
	out, _, _ := e.run("doctor")
	mustContain(t, out, "Check", "specs", "nix (Nix) 2.34.6", "flake.nix has no `sibian-os` input", "flake.lock does not pin")
}

func TestDNSZone(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run("dns", "chiangmai", "--zone")
	if code != 0 {
		t.Fatal(out)
	}
	mustContain(t, out, "zuchiangmai.com.", "pol.4seas.xyz.", "; chiangmai")
	if strings.Contains(out, "sg1.zuzalu.ink") {
		t.Fatal("dns chiangmai lists commons records")
	}
}
