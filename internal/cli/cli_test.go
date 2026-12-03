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

	"github.com/zuchiangmai/cclan/internal/clan"
	"github.com/zuchiangmai/cclan/internal/ui"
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
	mustContain(t, out, "DESCRIPTION", "COMMANDS", "SEE ALSO", "NOTICE:", "city new {name}", "city found {name}", "city coordinator {name} {did}", "node show {node}", "web")
	if strings.Contains(out, "audit") || strings.Contains(out, "peer add") || strings.Contains(out, "node import") || strings.Contains(out, "Embassy") {
		t.Fatalf("V0.2 commands are gone:\n%s", out)
	}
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
	mustContain(t, out, "chiangmai   ready     own node", "tokyo       ready     node sg1", "montenegro  archived")
	out, _, _ = e.run("city", "show", "tokyo")
	mustContain(t, out, "https://tokyo.zuzalu.ink", "zuzalu-sg1", "@zutokyo", "/var/lib/pol/tokyo",
		"did:zu:ewvi7nxzyoun6zhxrhs64oiz", "DEEPSEEK_API_KEY SONIOX_API_KEY  (clan vars prompts)",
		"cclan city found tokyo --write", "sign in with the coordinator identity")
	// lanna has nobody to appoint yet.
	_, errOut, _ := e.run("city", "show", "lanna")
	mustContain(t, errOut, "warn: (lanna) has no coordinators")
	out, _, _ = e.run("city", "show", "lanna")
	mustContain(t, out, "cclan city coordinator lanna <did:zu> --write")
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
	if err := json.Unmarshal([]byte(out), &res); err != nil || !res.OK || len(res.Warnings) != 1 {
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
	mustContain(t, out, "cclan-pol", "zuzalu-portal", "(zuzalu-hub) is updated too", "clan machines update zuzalu-hub zuzalu-sg1")
	if out, _, code := e.run("gen", "--write"); code != 0 || !strings.Contains(out, "written") {
		t.Fatal(out)
	}
	if _, _, code := e.run("check"); code != 0 {
		t.Fatal("check after gen")
	}
}

func TestCityNew(t *testing.T) {
	e := newEnv(t)
	out, errOut, code := e.run("city", "new", "berlin", "--name", "Zuzalu Berlin", "--apps", "+sola,-tape",
		"--coordinator", "did:zu:ewvi7nxzyoun6zhxrhs64oiz", "--admit", "open", "--handles", "--services", "ai,sola", "--write")
	if code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	mustContain(t, out, "placed on sg1", "cities/berlin.toml", "stage ready, on node sg1", "https://berlin.zuzalu.ink")
	data, _ := os.ReadFile(filepath.Join(e.dir, "cities", "berlin.toml"))
	mustContain(t, string(data), `plan = "custom"`, `"sola"`, `node = "sg1"`, `coordinators = ["did:zu:ewvi7nxzyoun6zhxrhs64oiz"]`,
		`admit = "open"`, `handles = true`, `services = ["ai", "sola"]`)
	if _, errOut, code := e.run("city", "new", "rome", "--coordinator", strings.Repeat("ab", 32)); code != 1 || !strings.Contains(errOut, "is not a did:zu or did:web") {
		t.Fatalf("V0.2 identity as coordinator: %d %s", code, errOut)
	}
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
	mustContain(t, string(data), `display = "Zuzalu Seoul"`, `lang = "ko"`, `plan = "minimal"`, `order = "o_1"`, `contact = "a@b.c"`, `# coordinators = [`,
		`services = ["link", "geo", "sola"]`)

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
	mustContain(t, out, "dedicated to (zurich)", "zurich", "zu.ch", "manual")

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

func TestCoordinatorAndFound(t *testing.T) {
	e := newEnv(t)
	did := "did:zu:abcdefghijklmnopqrstuvwx"
	out, errOut, code := e.run("city", "coordinator", "lanna", did, "--write")
	if code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	data, _ := os.ReadFile(filepath.Join(e.dir, "cities", "lanna.toml"))
	mustContain(t, string(data), `coordinators = ["`+did+`"]`)
	if out, _, _ := e.run("city", "coordinator", "lanna", did); !strings.Contains(out, "already a coordinator") {
		t.Fatal(out)
	}
	if out, errOut, code := e.run("city", "coordinator", "lanna", did, "--remove", "--write"); code != 0 || !strings.Contains(out, "no longer appointed") {
		t.Fatalf("%s %s", out, errOut)
	}
	if _, errOut, code := e.run("city", "coordinator", "lanna", strings.Repeat("cd", 32)); code != 1 || !strings.Contains(errOut, "not a did:zu") {
		t.Fatalf("V0.2 identity: %d %s", code, errOut)
	}

	// The host answers which city it operates.
	city := "did:zu:ewvi7nxzyoun6zhxrhs64oiz"
	e.http["GET tokyo.zuzalu.ink/.well-known/pol-city"] = respond(200, `{"did":"`+city+`","name":"Zuzalu Tokyo","listed":true}`)
	out, _, code = e.run("city", "found", "tokyo")
	if code != 0 {
		t.Fatal(out)
	}
	mustContain(t, out, "city DID from https://tokyo.zuzalu.ink/.well-known/pol-city", `would set did = "`+city+`"`, "NOTICE:")
	e.http["GET tokyo.zuzalu.ink/.well-known/pol-city"] = respond(200, `{"did":"`+city+`","name":"Zuzalu Tokyo","listed":true}`)
	if out, errOut, code := e.run("city", "found", "tokyo", "--write"); code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	data, _ = os.ReadFile(filepath.Join(e.dir, "cities", "tokyo.toml"))
	mustContain(t, string(data), `did = "`+city+`"`)
	// From then on the layer no longer lets the host make a city.
	if _, _, code := e.run("gen", "--write"); code != 0 {
		t.Fatal("gen")
	}
	clanJSON, _ := os.ReadFile(filepath.Join(e.dir, "cclan", "clan.json"))
	if !strings.Contains(string(clanJSON), `"create": false`) {
		t.Fatal("a founded city's layer still creates")
	}
	out, _, _ = e.run("city", "ls")
	mustContain(t, out, "tokyo       live")
	// A city that is not up says so.
	if _, errOut, code := e.run("city", "found", "lanna"); code != 1 || !strings.Contains(errOut, "or pass --did") {
		t.Fatalf("lanna: %d %s", code, errOut)
	}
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
	mustContain(t, out, "# => https://tokyo.zuzalu.ink", "(tokyo) next:", "cclan city found tokyo --write")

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
	mustContain(t, out, "clan backups create chiangmai-node", "cclan up commons --write", "the registry lists it as archived")
	reg, _ := os.ReadFile(filepath.Join(e.dir, "cclan", "clan.json"))
	var doc map[string]any
	_ = json.Unmarshal(reg, &doc)
	cities := obj(doc, "inventory", "instances", "cclan-pol", "roles", "node", "machines", "zuzalu-sg1", "settings")["cities"]
	if strings.Contains(fmt.Sprint(cities), "lanna.zuzalu.ink") {
		t.Fatalf("archived city still on the node: %v", cities)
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
	recorded := "did:zu:ewvi7nxzyoun6zhxrhs64oiz"
	p := filepath.Join(e.dir, "cities", "chiangmai.toml")
	data, _ := os.ReadFile(p)
	data = []byte(strings.Replace(string(data), "handles = true", "handles = true\ndid = \""+recorded+"\"", 1))
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	card := func(did string) *http.Response {
		return respond(200, `{"did":"`+did+`","name":"Zuzalu ChiangMai","listed":true}`)
	}
	e.http["GET zuchiangmai.com/.well-known/pol-city"] = card(recorded)
	e.http["GET chiangmai.zuzalu.ink/.well-known/pol-city"] = card("did:zu:aaaaaaaaaaaaaaaaaaaaaaaa")
	e.http["GET zuchiangmai.com/.well-known/zu-svc"] = respond(200, "")
	e.http["GET tokyo.zuzalu.ink/.well-known/pol-city"] = card("did:zu:bbbbbbbbbbbbbbbbbbbbbbbb")
	e.http["GET tokyo.zuzalu.ink/.well-known/zu-svc"] = respond(200, "")
	e.http["GET lanna.zuzalu.ink/.well-known/pol-city"] = respond(200, `<html>`)
	e.http["GET lanna.zuzalu.ink/.well-known/zu-svc"] = respond(502, "")
	e.http["GET zuzalu.ink/.well-known/cclan/registry.json"] = respond(200, `{}`)
	out, errOut, code := e.run("status")
	if code != 1 || !strings.Contains(errOut, "3 of 8 checks failing") {
		t.Fatalf("status: %d %s %s", code, out, errOut)
	}
	mustContain(t, out, "live", recorded, "operates did:zu:aaaaaaaaaaaaaaaaaaaaaaaa, recorded "+recorded,
		"record it: cclan city found tokyo --write", "is not a pol V0.3 host's answer", "Bad Gateway")
}

func TestInit(t *testing.T) {
	e := newEnv(t)
	e.dir = t.TempDir()
	out, _, code := e.run("init", "fed", "--domain", "zu.example", "--pol", "git+file:///src/pol", "--write")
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
	mustContain(t, string(flake), `pol.url = "git+file:///src/pol";`)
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
	mustContain(t, out, "Check", "specs", "nix (Nix) 2.34.6", "flake input pol", "flake.lock does not pin")

	// a flake that lost its pol input
	flake := filepath.Join(e.dir, "flake.nix")
	data, err := os.ReadFile(flake)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(flake, []byte(strings.ReplaceAll(string(data), "pol.url", "polx.url")), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, _ = e.run("doctor")
	mustContain(t, out, "flake.nix has no `pol` input")
}

func TestDNSZone(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run("dns", "chiangmai", "--zone")
	if code != 0 {
		t.Fatal(out)
	}
	mustContain(t, out, "zuchiangmai.com.", "chiangmai.zuzalu.ink.", "*.zuchiangmai.com.", "; chiangmai")
	if strings.Contains(out, "sg1.zuzalu.ink") {
		t.Fatal("dns chiangmai lists commons records")
	}
}
