package compile

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zuchiangmai/cclan/internal/spec"
)

var update = flag.Bool("update", false, "rewrite the generated files of the example")

const example = "../../examples/zuzalu"

func compileExample(t *testing.T) *Artifacts {
	t.Helper()
	repo, err := spec.Load(example)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Compile(repo)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// The committed example output is the golden file: it must always be what
// `cclan gen --write` would produce. Regenerate with `go test ./... -update`.
func TestExampleIsUpToDate(t *testing.T) {
	files, err := compileExample(t).Files()
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range files {
		full := filepath.Join(example, path)
		if *update {
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("%v (run go test ./internal/compile -update)", err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale, run `go test ./internal/compile -update`", path)
		}
	}
}

func TestDeterministic(t *testing.T) {
	a, _ := compileExample(t).Files()
	b, _ := compileExample(t).Files()
	for k := range a {
		if !bytes.Equal(a[k], b[k]) {
			t.Fatalf("%s differs between two compilations", k)
		}
	}
}

func dig(t *testing.T, v any, path ...string) any {
	t.Helper()
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("%v: not an object at %s", path, p)
		}
		v, ok = m[p]
		if !ok {
			t.Fatalf("missing %s in %v", p, path)
		}
	}
	return v
}

// node returns the compiled settings of a node's machine.
func node(t *testing.T, a *Artifacts, machine string) map[string]any {
	t.Helper()
	return dig(t, a.Clan, "inventory", "instances", "cclan-sibian", "roles", "node", "machines", machine, "settings").(map[string]any)
}

func TestTenancy(t *testing.T) {
	a := compileExample(t)
	// Stewards reach their own city through its tag, not other cities.
	keys := dig(t, a.Clan, "inventory", "instances", "cclan-sshd", "roles", "server", "tags", "city-chiangmai", "settings", "authorizedKeys").(map[string]any)
	if _, ok := keys["steward-bob"]; !ok || len(keys) != 1 {
		t.Fatalf("chiangmai keys = %v", keys)
	}
	// Secrets of a city machine are decryptable by its stewards and operators only.
	hosts := dig(t, a.Clan, "vars", "settings", "recipients", "hosts").(map[string]any)
	if r := hosts["chiangmai-node"].([]string); len(r) != 2 {
		t.Fatalf("chiangmai-node recipients = %v", r)
	}
	// The shared node is a commons machine: no city's steward reaches it.
	if _, ok := hosts["zuzalu-sg1"]; ok {
		t.Fatal("a city steward can decrypt the shared node")
	}
	// The vault is not its own backup client; every node is one.
	clients := dig(t, a.Clan, "inventory", "instances", "cclan-backup", "roles", "client", "machines").(map[string]any)
	if _, ok := clients["zuzalu-hub"]; ok {
		t.Fatal("vault backs up to itself")
	}
	for _, m := range []string{"zuzalu-sg1", "chiangmai-node"} {
		if _, ok := clients[m]; !ok {
			t.Fatalf("node %s is not backed up", m)
		}
	}
}

func TestNodes(t *testing.T) {
	a := compileExample(t)
	sg1 := node(t, a, "zuzalu-sg1")
	// A shared node is a door: its own domain in base.txt, every city's
	// domain in Caddy, archived cities off it.
	if fmt.Sprint(sg1["base"]) != "[sg1.zuzalu.ink]" {
		t.Fatalf("sg1 base = %v", sg1["base"])
	}
	if got := fmt.Sprint(sg1["hosts"]); got != "[lanna.zuzalu.ink sg1.zuzalu.ink tokyo.zuzalu.ink]" {
		t.Fatalf("sg1 hosts = %s", got)
	}
	// Founders stay on founders.txt until their city is founded.
	if got := fmt.Sprint(sg1["founders"]); !strings.HasPrefix(got, "[5f2b8c0d") {
		t.Fatalf("sg1 founders = %s", got)
	}
	cm := node(t, a, "chiangmai-node")
	if len(cm["founders"].([]string)) != 0 {
		t.Fatalf("a founded city's founder is still on founders.txt: %v", cm["founders"])
	}
	// A dedicated node belongs to its city: no door, home.txt is the city.
	if _, ok := cm["base"]; ok {
		t.Fatal("dedicated node has a base.txt")
	}
	if cm["home"] != "a53344a58e416ba9439fb91f91b3e548f76f837b2e890c38fff35958273626c3" {
		t.Fatalf("chiangmai home = %v", cm["home"])
	}
	if cm["origin"] != "sibian-os.exe.xyz/log" {
		t.Fatalf("an imported node keeps its log origin, got %v", cm["origin"])
	}
	// Every node cosigns every other node and the peers, never itself.
	ws := sg1["witnesses"].([]any)
	if len(ws) != 2 || sg1["quorum"] != 1 {
		t.Fatalf("sg1 witnesses = %v quorum %v", ws, sg1["quorum"])
	}
	for _, w := range ws {
		w := w.(map[string]any)
		if strings.HasPrefix(w["name"].(string), "sg1.") {
			t.Fatal("sg1 witnesses itself")
		}
		if w["name"] == "sibian-os.exe.xyz/witness" && w["url"] != "https://zuchiangmai.com/log/witness" {
			t.Fatalf("witness url follows the node's domain, got %v", w["url"])
		}
	}
	watch := cm["watch"].([]any)
	if len(watch) != 2 || watch[0].(map[string]any)["origin"] != "sg1.zuzalu.ink/log" || watch[1].(map[string]any)["origin"] != "localfirst-city.exe.xyz/log" {
		t.Fatalf("chiangmai watch = %v", watch)
	}
	if len(a.Pending) != 0 {
		t.Fatalf("pending = %v", a.Pending)
	}
}

func TestPendingKeys(t *testing.T) {
	dir := t.TempDir()
	copyDir(t, example, dir)
	if err := os.RemoveAll(filepath.Join(dir, "vars")); err != nil {
		t.Fatal(err)
	}
	repo, err := spec.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Compile(repo)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(a.Pending) != "[chiangmai sg1]" {
		t.Fatalf("pending = %v", a.Pending)
	}
	// Without keys a node is witnessed by the peers only, and asks one.
	sg1 := node(t, a, "zuzalu-sg1")
	if len(sg1["witnesses"].([]any)) != 1 || sg1["quorum"] != 1 {
		t.Fatalf("sg1 = %v", sg1)
	}
}

func copyDir(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.Walk(from, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRegistry(t *testing.T) {
	r := compileExample(t).Registry
	if r.Version != 2 || r.Portal != "https://zuzalu.ink" {
		t.Fatalf("registry header = %+v", r)
	}
	// /api/check answers "taken" for cities and shared nodes, and "reserved".
	if got := strings.Join(r.Taken, " "); got != "chiangmai lanna montenegro sg1 tokyo" {
		t.Fatalf("taken = %s", got)
	}
	stages := map[string]spec.Stage{}
	for _, c := range r.Cities {
		stages[c.Name] = c.Stage
		if c.Name == "tokyo" && c.Order != "o_7f3k2" {
			t.Fatalf("tokyo order = %q", c.Order)
		}
	}
	want := map[string]spec.Stage{"chiangmai": spec.StageLive, "tokyo": spec.StageReady, "lanna": spec.StageReady, "montenegro": spec.StageArchived}
	if fmt.Sprint(stages) != fmt.Sprint(want) {
		t.Fatalf("stages = %v", stages)
	}
	// The organizer's contact never leaves the repository.
	files, _ := compileExample(t).Files()
	if bytes.Contains(files[RegistryFile], []byte("@zutokyo")) {
		t.Fatal("registry leaks a contact")
	}
	if len(r.Nodes) != 2 || r.Nodes[1].Log == "" || len(r.Peers) != 1 {
		t.Fatalf("nodes = %+v peers = %+v", r.Nodes, r.Peers)
	}
}

func TestDNS(t *testing.T) {
	recs := compileExample(t).DNS
	find := func(name, typ string) *Record {
		for i := range recs {
			if recs[i].Name == name && recs[i].Type == typ {
				return &recs[i]
			}
		}
		return nil
	}
	if r := find("tokyo.zuzalu.ink", "A"); r == nil || r.Value != "203.0.113.20" || r.Owner != "tokyo" {
		t.Fatalf("a shared city points at its node: %+v", r)
	}
	if r := find("pol.4seas.xyz", "A"); r == nil || r.Value != "203.0.113.10" || r.Zone() != "4seas.xyz" {
		t.Fatalf("alias record = %+v", r)
	}
	if find("montenegro.zuzalu.ink", "A") != nil {
		t.Fatal("archived city still has a record")
	}
}

func TestInstanceCollision(t *testing.T) {
	dir := t.TempDir()
	write := func(path, body string) {
		full := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("cclan.toml", `[federation]
name = "zu"
domain = "zu.example"
[[operators]]
name = "ops"
ssh = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFCdwD3+NJpls+Qm127h++F43B4qg7wLkNUH4R1vwCLW"
`)
	common := "[hosting]\nmode = \"dedicated\"\n[machines.m]\nhost = \"192.0.2.1\"\n[node]\n"
	write("cities/abc.toml", "version = 2\n[city]\n"+common+"[blocks.app.def-x]\nimage = \"i\"\nmachine = \"m\"\n")
	write("cities/abc-def.toml", "version = 2\n[city]\n"+strings.Replace(common, "192.0.2.1", "192.0.2.2", 1)+"[blocks.app.x]\nimage = \"i\"\nmachine = \"m\"\n")
	repo, err := spec.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compile(repo); err == nil || !strings.Contains(err.Error(), "instance name abc-def-x is produced by both") {
		t.Fatalf("expected collision error, got %v", err)
	}
}
