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

// node returns the compiled @cclan/pol settings of a machine.
func node(t *testing.T, a *Artifacts, machine string) map[string]any {
	t.Helper()
	return dig(t, a.Clan, "inventory", "instances", "cclan-pol", "roles", "node", "machines", machine, "settings").(map[string]any)
}

// city returns one city entry of a machine's settings.
func city(t *testing.T, settings map[string]any, name string) map[string]any {
	t.Helper()
	for _, c := range settings["cities"].([]any) {
		if c := c.(map[string]any); c["name"] == name {
			return c
		}
	}
	t.Fatalf("no city %s in %v", name, settings["cities"])
	return nil
}

// patch finds a layer patch by its op and row id.
func patch(t *testing.T, layer obj, op, id string) obj {
	t.Helper()
	for _, p := range layer["patches"].([]any) {
		if p := p.(obj); p["op"] == op && p["id"] == id {
			return p
		}
	}
	return nil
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

func TestCities(t *testing.T) {
	a := compileExample(t)
	repo, _ := spec.Load(example)
	sg1 := node(t, a, "zuzalu-sg1")
	if sg1["directory"] != "https://plc.zuzalu.ink" || sg1["input"] != "pol" {
		t.Fatalf("sg1 = %v", sg1)
	}
	// One machine, several cities, each its own host; archived ones are off it.
	if got := len(sg1["cities"].([]any)); got != 2 {
		t.Fatalf("sg1 runs %d cities", got)
	}
	tokyo := city(t, sg1, "tokyo")
	port := spec.DefaultPort("tokyo")
	if tokyo["port"] != port || tokyo["relayPort"] != port+spec.RelayOffset || fmt.Sprint(tokyo["hosts"]) != "[tokyo.zuzalu.ink]" {
		t.Fatalf("tokyo = %v", tokyo)
	}
	// Only the names of the keys: their values are clan vars prompts.
	if got := fmt.Sprint(tokyo["keys"]); got != "[DEEPSEEK_API_KEY SONIOX_API_KEY]" {
		t.Fatalf("tokyo keys = %s", got)
	}
	layer := tokyo["layer"].(obj)
	http := patch(t, layer, "config", "http")["config"].(obj)
	if http["port"] != port || http["hostname"] != "127.0.0.1" || fmt.Sprint(http["origins"]) != "[https://tokyo.zuzalu.ink]" {
		t.Fatalf("tokyo http = %v", http)
	}
	cities := patch(t, layer, "config", "cities")["config"].(obj)
	if cities["keyFile"] != "/var/lib/pol/tokyo/city.json" || cities["create"] != true || cities["admit"] != "manual" ||
		cities["name"] != "Zuzalu Tokyo" || fmt.Sprint(cities["appoint"]) != "[did:zu:ewvi7nxzyoun6zhxrhs64oiz]" {
		t.Fatalf("tokyo cities = %v", cities)
	}
	for _, id := range []string{"near", "ai", "stt", "link", "geo", "sola"} {
		if p := patch(t, layer, "disabled", id); p == nil || p["disabled"] != false {
			t.Fatalf("tokyo: %s is not turned on", id)
		}
	}
	if patch(t, layer, "disabled", "art") != nil || patch(t, layer, "disabled", "social") != nil {
		t.Fatal("tokyo turns on a service it did not ask for")
	}
	if g := patch(t, layer, "config", "garden")["config"].(obj); g["domain"] != "" {
		t.Fatalf("tokyo has no handles, garden = %v", g)
	}
	// A dedicated city with handles: garden.domain is the city's domain.
	cm := city(t, node(t, a, "chiangmai-node"), "chiangmai")
	if cm["handles"] != true {
		t.Fatal("chiangmai handles")
	}
	if g := patch(t, cm["layer"].(obj), "config", "garden")["config"].(obj); g["domain"] != "zuchiangmai.com" {
		t.Fatalf("chiangmai garden = %v", g)
	}
	// Once the DID is recorded, a missing key file is an error, never a second city.
	c := repo.City("tokyo")
	c.DID = "did:zu:ewvi7nxzyoun6zhxrhs64oiz"
	if Layer(repo.Federation, c)["patches"].([]any)[4].(obj)["config"].(obj)["create"] != false {
		t.Fatal("a founded city may still be created again")
	}
	// No V0.2 instance is left.
	if _, ok := a.Clan["inventory"].(obj)["instances"].(obj)["cclan-sibian"]; ok {
		t.Fatal("cclan-sibian is still compiled")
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
	if r.Version != spec.Version || r.Portal != "https://zuzalu.ink" || r.Directory != "https://plc.zuzalu.ink" {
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
	want := map[string]spec.Stage{"chiangmai": spec.StageReady, "tokyo": spec.StageReady, "lanna": spec.StageReady, "montenegro": spec.StageArchived}
	if fmt.Sprint(stages) != fmt.Sprint(want) {
		t.Fatalf("stages = %v", stages)
	}
	// The organizer's contact never leaves the repository.
	files, _ := compileExample(t).Files()
	if bytes.Contains(files[RegistryFile], []byte("@zutokyo")) {
		t.Fatal("registry leaks a contact")
	}
	if len(r.Nodes) != 2 || r.Nodes[1].Name != "sg1" || len(r.Nodes[1].Cities) != 2 {
		t.Fatalf("nodes = %+v", r.Nodes)
	}
	// Coordinators are people: their DIDs stay in the repository too.
	if bytes.Contains(files[RegistryFile], []byte("ewvi7nxzyoun6zhxrhs64oiz")) {
		t.Fatal("registry lists a coordinator")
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
	if r := find("chiangmai.zuzalu.ink", "A"); r == nil || r.Value != "203.0.113.10" || r.Zone() != "zuzalu.ink" {
		t.Fatalf("alias record = %+v", r)
	}
	if r := find("*.zuchiangmai.com", "A"); r == nil || r.Value != "203.0.113.10" || r.Zone() != "zuchiangmai.com" {
		t.Fatalf("handles need a wildcard record: %+v", r)
	}
	if find("*.tokyo.zuzalu.ink", "A") != nil {
		t.Fatal("a city without handles has a wildcard record")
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
	write("cities/abc.toml", "version = 3\n[city]\n"+common+"[blocks.app.def-x]\nimage = \"i\"\nmachine = \"m\"\n")
	write("cities/abc-def.toml", "version = 3\n[city]\n"+strings.Replace(common, "192.0.2.1", "192.0.2.2", 1)+"[blocks.app.x]\nimage = \"i\"\nmachine = \"m\"\n")
	repo, err := spec.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compile(repo); err == nil || !strings.Contains(err.Error(), "instance name abc-def-x is produced by both") {
		t.Fatalf("expected collision error, got %v", err)
	}
}
