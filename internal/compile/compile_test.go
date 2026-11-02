package compile

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kurtpan666/cclan/internal/spec"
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

func TestTenancy(t *testing.T) {
	a := compileExample(t)
	// Stewards reach their own city through its tag, not other cities.
	keys := dig(t, a.Clan, "inventory", "instances", "cclan-sshd", "roles", "server", "tags", "city-4seas", "settings", "authorizedKeys").(map[string]any)
	if _, ok := keys["steward-bob"]; !ok || len(keys) != 1 {
		t.Fatalf("4seas keys = %v", keys)
	}
	// Archived cities leave the inventory entirely.
	machines := dig(t, a.Clan, "inventory", "machines").(map[string]any)
	for id := range machines {
		if strings.HasPrefix(id, "montenegro") {
			t.Fatalf("archived city machine %s in inventory", id)
		}
	}
	if _, ok := a.Instances["montenegro-portal"]; ok {
		t.Fatal("archived city has instances")
	}
	// Secrets of a city machine are decryptable by its stewards and operators only.
	hosts := dig(t, a.Clan, "vars", "settings", "recipients", "hosts").(map[string]any)
	pol := hosts["4seas-pol"].([]string)
	if len(pol) != 2 {
		t.Fatalf("4seas-pol recipients = %v", pol)
	}
	for _, r := range pol {
		if strings.Contains(r, "Lla8") || strings.HasSuffix(r, "@example") {
			t.Fatalf("unexpected recipient %q", r)
		}
	}
	// The vault is not its own backup client; the NAT-only venue still is.
	clients := dig(t, a.Clan, "inventory", "instances", "cclan-backup", "roles", "client", "machines").(map[string]any)
	if _, ok := clients["zuzalu-hub"]; ok {
		t.Fatal("vault backs up to itself")
	}
	if _, ok := clients["lanna-venue"]; !ok {
		t.Fatal("venue is not backed up")
	}
}

func TestRegistry(t *testing.T) {
	r := compileExample(t).Registry
	if r.Identity.DIDMethod != "zu" || r.Commons.PLC != "https://plc.zuzalu.ink" {
		t.Fatalf("registry header = %+v", r)
	}
	if len(r.Cities) != 3 {
		t.Fatalf("cities = %d", len(r.Cities))
	}
	for _, c := range r.Cities {
		switch c.Name {
		case "montenegro":
			if c.PDS != nil || c.Portal != "" {
				t.Fatalf("archived city exposes endpoints: %+v", c)
			}
		case "lanna":
			if c.Window == nil || c.PDS.Invites != "open" {
				t.Fatalf("lanna = %+v", c)
			}
		}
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
	if r := find("*.4seas.xyz", "A"); r == nil || r.Value != "203.0.113.10" || r.Zone() != "4seas.xyz" {
		t.Fatalf("wildcard handle record = %+v", r)
	}
	if r := find("pol.lanna.zuzalu.ink", "A"); r == nil || r.Zone() != "zuzalu.ink" {
		t.Fatalf("lanna pds record = %+v", r)
	}
	for _, r := range recs {
		if strings.Contains(r.Name, "venue") {
			t.Fatalf("machine without host has a record: %+v", r)
		}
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
	write("cities/a.toml", "[city]\ndomain = \"a.example\"\n[machines.m]\n[blocks.app.pds-x]\nimage = \"i\"\n")
	write("cities/a-pds.toml", "[city]\ndomain = \"b.example\"\n[machines.n]\n[blocks.app.x]\nimage = \"i\"\n")
	repo, err := spec.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compile(repo); err == nil || !strings.Contains(err.Error(), "instance name a-pds-x is produced by both") {
		t.Fatalf("expected collision error, got %v", err)
	}
}
