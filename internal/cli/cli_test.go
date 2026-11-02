package cli

import (
	"bytes"
	"context"
	"encoding/json"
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
	if code != 0 || !strings.HasPrefix(out, "cclan\n=====\n") {
		t.Fatalf("code %d, out:\n%s", code, out)
	}
	mustContain(t, out, "Commands: [help, init, city,", "NOTICE:", "city new {name}", "sunset {city}")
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
	mustContain(t, out, "Name", "====", "commons", "4seas", "permanent", "lanna", "upcoming", "opens in 69 days", "montenegro", "archived")

	out, _, _ = e.run("city", "show", "4seas")
	mustContain(t, out, " cclan  • 4seas", "pds", "https://pol.4seas.xyz  handles .4seas.xyz", "clan tag", "city-4seas")

	out, _, _ = e.run("city", "ls", "--json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 4 {
		t.Fatalf("json: %v %s", err, out)
	}
}

func TestCheckGenPlan(t *testing.T) {
	e := newEnv(t)
	if out, errOut, code := e.run("check"); code != 0 {
		t.Fatalf("check: %d\n%s%s", code, out, errOut)
	}
	// A new machine makes the generated files stale.
	f := filepath.Join(e.dir, "cities", "lanna.toml")
	data, _ := os.ReadFile(f)
	data = append(data, []byte("\n[machines.annex]\nhost = \"192.0.2.45\"\n")...)
	if err := os.WriteFile(f, data, 0o644); err != nil {
		t.Fatal(err)
	}
	_, errOut, code := e.run("check")
	if code != 1 || !strings.Contains(errOut, "out of date, run `cclan gen --write`") {
		t.Fatalf("stale check: %d %s", code, errOut)
	}
	out, _, _ := e.run("plan", "lanna")
	mustContain(t, out, "+       machine   lanna-annex", "(lanna-annex) is not installed yet")
	if strings.Contains(out, "4seas") {
		t.Fatalf("plan for lanna mentions 4seas:\n%s", out)
	}
	out, _, _ = e.run("gen")
	mustContain(t, out, "cclan/clan.json      changed", "NOTICE:")
	out, _, _ = e.run("gen", "--write")
	mustContain(t, out, "written")
	out, _, _ = e.run("plan")
	mustContain(t, out, "nothing to plan")
}

func TestCityNew(t *testing.T) {
	e := newEnv(t)
	args := []string{"city", "new", "chiang", "--domain", "chiang.zuzalu.ink", "--host", "192.0.2.80", "--popup", "--opens", "2027-05-01", "--closes", "2027-05-31"}
	out, _, code := e.run(args...)
	if code != 0 {
		t.Fatal(out)
	}
	mustContain(t, out, "(chiang) would write cities/chiang.toml", `kind = "popup"`, `name = "bob"`, "NOTICE:")
	if _, err := os.Stat(filepath.Join(e.dir, "cities", "chiang.toml")); err == nil {
		t.Fatal("dry run wrote the file")
	}
	out, _, code = e.run(append(args, "--write")...)
	if code != 0 {
		t.Fatal(out)
	}
	mustContain(t, out, "(chiang) city written to cities/chiang.toml", "phase upcoming")
	if _, errOut, code := e.run(append(args, "--write")...); code != 1 || !strings.Contains(errOut, "already exists") {
		t.Fatalf("duplicate: %d %s", code, errOut)
	}
	// A clash with an existing city is caught before writing.
	_, errOut, code := e.run("city", "new", "dup", "--domain", "4seas.xyz", "--write")
	if code != 1 || !strings.Contains(errOut, "already used by city (4seas)") {
		t.Fatalf("clash: %d %s", code, errOut)
	}
}

func TestUpInstallsThenUpdates(t *testing.T) {
	e := newEnv(t)
	e.now = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	out, _, code := e.run("up", "lanna", "--install", "--write")
	if code != 0 {
		t.Fatal(out)
	}
	want := []string{
		"clan machines init-hardware-config lanna-edge --target-host root@192.0.2.44",
		"clan templates apply disk ext4-single-disk lanna-edge --set mainDisk /dev/vda",
		"clan machines install lanna-edge --target-host root@192.0.2.44 --yes",
	}
	if strings.Join(e.runner.Ran, "\n") != strings.Join(want, "\n") {
		t.Fatalf("ran:\n%s", strings.Join(e.runner.Ran, "\n"))
	}
	mustContain(t, out, "(lanna-venue) has no public host", "# => https://pol.lanna.zuzalu.ink")

	// clan recorded the install: the next `up` generates vars and updates.
	inv := `{"machines": {"lanna-edge": {"installedAt": 1798000000}}}`
	if err := os.WriteFile(filepath.Join(e.dir, "inventory.json"), []byte(inv), 0o644); err != nil {
		t.Fatal(err)
	}
	e.runner.Ran = nil
	if out, _, code := e.run("up", "lanna", "--write"); code != 0 {
		t.Fatal(out)
	}
	want = []string{"clan vars generate lanna-edge", "clan machines update lanna-edge"}
	if strings.Join(e.runner.Ran, "\n") != strings.Join(want, "\n") {
		t.Fatalf("ran:\n%s", strings.Join(e.runner.Ran, "\n"))
	}
}

func TestUpRespectsLifecycle(t *testing.T) {
	e := newEnv(t)
	e.now = time.Date(2027, 3, 20, 12, 0, 0, 0, time.UTC)
	_, errOut, code := e.run("up", "lanna")
	if code != 1 || !strings.Contains(errOut, "closed 10 days ago; run `cclan sunset lanna --write`") {
		t.Fatalf("sunset city: %d %s", code, errOut)
	}
	out, _, _ := e.run("up", "montenegro")
	mustContain(t, out, "(montenegro) is archived, nothing to deploy")
	if out, _, code := e.run("up", "lanna", "--force"); code != 0 || !strings.Contains(out, "not installed yet") {
		t.Fatalf("--force: %d %s", code, out)
	}
}

func TestSunset(t *testing.T) {
	e := newEnv(t)
	e.now = time.Date(2027, 3, 20, 12, 0, 0, 0, time.UTC)
	if err := os.MkdirAll(filepath.Join(e.dir, "machines", "lanna-edge"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.dir, "machines", "lanna-edge", "facter.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.http["GET pol.lanna.zuzalu.ink/xrpc/com.atproto.sync.listRepos"] = respond(200, `{"repos":[{"did":"did:zu:a"},{"did":"did:zu:b"}]}`)
	out, _, code := e.run("sunset", "lanna", "--write")
	if code != 0 {
		t.Fatal(out)
	}
	mustContain(t, out, "(lanna) 2 accounts on https://pol.lanna.zuzalu.ink", "migrate their account", "(lanna) archived")
	if strings.Join(e.runner.Ran, "\n") != "clan backups create lanna-edge" {
		t.Fatalf("ran: %v", e.runner.Ran)
	}
	data, _ := os.ReadFile(filepath.Join(e.dir, "cities", "lanna.toml"))
	if !strings.Contains(string(data), "kind = \"popup\"\nstatus = \"archived\"\n") {
		t.Fatalf("status not set:\n%s", data)
	}
	clanJSON, _ := os.ReadFile(filepath.Join(e.dir, "cclan", "clan.json"))
	if strings.Contains(string(clanJSON), "lanna-edge") {
		t.Fatal("archived city still in the inventory")
	}
	if out, errOut, code := e.run("check"); code != 0 {
		t.Fatalf("check after sunset: %s %s", out, errOut)
	}
	if _, errOut, _ := e.run("sunset", "4seas"); !strings.Contains(errOut, "permanent city") {
		t.Fatalf("permanent: %s", errOut)
	}
}

func TestSSH(t *testing.T) {
	e := newEnv(t)
	if _, _, code := e.run("ssh", "4seas"); code != 0 {
		t.Fatal("ssh 4seas")
	}
	if _, _, code := e.run("ssh", "lanna/venue"); code != 0 {
		t.Fatal("ssh lanna/venue")
	}
	if _, _, code := e.run("ssh", "commons/hub"); code != 0 {
		t.Fatal("ssh commons/hub")
	}
	want := "clan ssh 4seas-pol\nclan ssh lanna-venue\nclan ssh zuzalu-hub"
	if strings.Join(e.runner.Ran, "\n") != want {
		t.Fatalf("ran: %v", e.runner.Ran)
	}
	if _, errOut, _ := e.run("ssh", "lanna"); !strings.Contains(errOut, "has 2 machines, name one") {
		t.Fatalf("ambiguous: %s", errOut)
	}
}

func TestStatus(t *testing.T) {
	e := newEnv(t)
	for _, k := range []string{"GET zuzalu.ink/", "GET plc.zuzalu.ink/_health", "GET relay.zuzalu.ink/xrpc/_health",
		"GET 4seas.xyz/", "GET pol.4seas.xyz/xrpc/_health", "GET lanna.zuzalu.ink/", "GET pol.lanna.zuzalu.ink/xrpc/_health"} {
		e.http[k] = respond(200, "{}")
	}
	e.http["GET cas.4seas.xyz/healthz"] = respond(503, "")
	out, errOut, code := e.run("status")
	if code != 1 || !strings.Contains(errOut, "1 of 8 endpoints failing") {
		t.Fatalf("status: %d %s %s", code, out, errOut)
	}
	mustContain(t, out, "https://pol.4seas.xyz/xrpc/_health", "Service Unavailable")
	e.run("status", "lanna")
}

func TestInvite(t *testing.T) {
	e := newEnv(t)
	e.runner.Outputs["clan vars get 4seas-pol cclan-pds/admin-password"] = "s3cret\n"
	e.http["POST pol.4seas.xyz/xrpc/com.atproto.server.createInviteCodes"] = respond(200, `{"codes":[{"account":"admin","codes":["pol-4seas-xyz-abcde","pol-4seas-xyz-fghij"]}]}`)
	out, _, _ := e.run("invite", "4seas", "--count", "2")
	mustContain(t, out, "would create 2 invite codes on pol.4seas.xyz", "NOTICE:")
	out, errOut, code := e.run("invite", "4seas", "--count", "2", "--write")
	if code != 0 {
		t.Fatalf("%s %s", out, errOut)
	}
	mustContain(t, out, "pol-4seas-xyz-abcde\npol-4seas-xyz-fghij\n")
	req := e.sent[len(e.sent)-1]
	user, pass, ok := req.BasicAuth()
	body, _ := io.ReadAll(req.Body)
	if !ok || user != "admin" || pass != "s3cret" || string(body) != `{"codeCount":2,"useCount":1}` {
		t.Fatalf("request: %v %q %q %s", ok, user, pass, body)
	}
}

func TestInit(t *testing.T) {
	e := newEnv(t)
	e.dir = t.TempDir()
	out, _, code := e.run("init", "fed", "--domain", "zu.example", "--write")
	if code != 0 {
		t.Fatal(out)
	}
	root := filepath.Join(e.dir, "fed")
	data, err := os.ReadFile(filepath.Join(root, "cclan.toml"))
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, string(data), `name = "fed"`, `domain = "zu.example"`, `name = "bob"`, testKey)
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
	mustContain(t, out, "Check", "specs", "zuzalu, 3 cities", "nix (Nix) 2.34.6", "flake.nix has no `cclan` input")
}

func TestDNSZone(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run("dns", "4seas", "--zone")
	if code != 0 {
		t.Fatal(out)
	}
	mustContain(t, out, "*.4seas.xyz.", "pol.4seas.xyz.", "; 4seas")
	if strings.Contains(out, "plc.zuzalu.ink") {
		t.Fatal("dns 4seas lists commons records")
	}
}
