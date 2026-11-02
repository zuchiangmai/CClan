package spec

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const example = "../../examples/zuzalu"

func TestLoadExample(t *testing.T) {
	repo, err := Load(example)
	if err != nil {
		t.Fatalf("example should be valid:\n%v", err)
	}
	fed := repo.Federation
	if fed.Name != "zuzalu" || fed.InfraDomain != "infra.zuzalu.ink" || fed.Identity.DIDMethod != "zu" {
		t.Fatalf("federation = %+v", fed)
	}
	if got := fed.Operators[0].Recipient(); !strings.HasPrefix(got, "ssh-ed25519 AAAA") || strings.HasSuffix(got, "@example") {
		t.Fatalf("recipient should be the bare ssh key, got %q", got)
	}
	hub := fed.Commons.Machine("hub")
	if hub == nil || hub.ID != "zuzalu-hub" || hub.Target() != "root@198.51.100.7" {
		t.Fatalf("hub = %+v", hub)
	}
	if p := fed.Commons.Blocks.PLC; p.Hostname != "plc.zuzalu.ink" || p.Machine != "hub" || p.Port != 2582 {
		t.Fatalf("plc defaults = %+v", p)
	}
	if m := fed.Commons.Blocks.Mesh; !reflect.DeepEqual(m.Controllers, []string{"hub"}) {
		t.Fatalf("mesh controllers = %v", m.Controllers)
	}

	if names := cityNames(repo.Cities); !reflect.DeepEqual(names, []string{"4seas", "lanna", "montenegro"}) {
		t.Fatalf("cities = %v", names)
	}
	seas := repo.City("4seas")
	pds := seas.Blocks.PDS
	if pds.Hostname != "pol.4seas.xyz" || !reflect.DeepEqual(pds.Handles, []string{".4seas.xyz"}) || pds.Machine != "pol" {
		t.Fatalf("pds defaults = %+v", pds)
	}
	cas := seas.Blocks.Apps[0]
	if cas.Name != "cas" || cas.Env["SMTP_PORT"] != "587" || cas.PGScheme != "postgresql+psycopg" || len(cas.Prompts) != 2 {
		t.Fatalf("cas = %+v", cas)
	}
	lanna := repo.City("lanna")
	if lanna.Machine("venue").Target() != "" {
		t.Fatalf("a machine without host has no ssh target")
	}
	if lanna.Blocks.PDS.Hostname != "pol.lanna.zuzalu.ink" {
		t.Fatalf("lanna pds = %+v", lanna.Blocks.PDS)
	}
	if got := len(repo.Active()); got != 2 {
		t.Fatalf("active cities = %d", got)
	}
}

func cityNames(cs []*City) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

func TestPhases(t *testing.T) {
	repo, err := Load(example)
	if err != nil {
		t.Fatal(err)
	}
	lanna := repo.City("lanna")
	bkk := time.FixedZone("ICT", 7*3600)
	cases := []struct {
		at    time.Time
		phase Phase
		note  string
	}{
		{time.Date(2026, 11, 2, 12, 0, 0, 0, bkk), PhaseUpcoming, "opens in 69 days"},
		{time.Date(2027, 1, 9, 23, 59, 0, 0, bkk), PhaseUpcoming, "opens in 1 day"},
		{time.Date(2027, 1, 10, 0, 0, 0, 0, bkk), PhaseLive, "day 1 of 60"},
		{time.Date(2027, 3, 10, 23, 0, 0, 0, bkk), PhaseLive, "day 60 of 60"},
		{time.Date(2027, 3, 11, 0, 0, 0, 0, bkk), PhaseSunset, "closed 1 day ago"},
	}
	for _, c := range cases {
		if got := lanna.Phase(c.at); got != c.phase {
			t.Errorf("%s: phase = %s, want %s", c.at, got, c.phase)
		}
		if got := lanna.WindowNote(c.at); got != c.note {
			t.Errorf("%s: note = %q, want %q", c.at, got, c.note)
		}
	}
	if got := repo.City("4seas").Phase(time.Now()); got != PhaseLive {
		t.Errorf("4seas phase = %s", got)
	}
	if got := repo.City("montenegro").Phase(time.Now()); got != PhaseArchived {
		t.Errorf("montenegro phase = %s", got)
	}
}

// fixture writes a federation repo into a temp dir.
func fixture(t *testing.T, fed string, cities map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FederationFile), []byte(fed), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, CitiesDir), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range cities {
		if err := os.WriteFile(filepath.Join(dir, CitiesDir, name+".toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const okFed = `version = 1
[federation]
name = "zu"
domain = "zu.example"
[[operators]]
name = "ops"
ssh = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFCdwD3+NJpls+Qm127h++F43B4qg7wLkNUH4R1vwCLW ops"
`

func problems(t *testing.T, dir string) []string {
	t.Helper()
	_, err := Load(dir)
	var ps Problems
	if !errors.As(err, &ps) {
		t.Fatalf("expected problems, got %v", err)
	}
	var out []string
	for _, p := range ps {
		out = append(out, p.String())
	}
	return out
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestValidation(t *testing.T) {
	cases := []struct {
		name   string
		fed    string
		cities map[string]string
		want   string
	}{
		{
			name: "unknown key with suggestion",
			fed:  okFed,
			cities: map[string]string{"a": `[city]
domain = "a.example"
timezon = "UTC"
`},
			want: "cities/a.toml:3: unknown key city.timezon, did you mean city.timezone?",
		},
		{
			name: "block on unknown machine",
			fed:  okFed,
			cities: map[string]string{"a": `[city]
domain = "a.example"
[machines.one]
host = "192.0.2.1"
[machines.two]
host = "192.0.2.2"
[blocks.pds]
machine = "three"
`},
			want: "cities/a.toml:7: blocks.pds.machine (three) is not a machine of (a), declared: one, two",
		},
		{
			name: "machine required when ambiguous",
			fed:  okFed,
			cities: map[string]string{"a": `[city]
domain = "a.example"
[machines.one]
[machines.two]
[blocks.portal]
`},
			want: "cities/a.toml:5: blocks.portal.machine is required when (a) has more than one machine",
		},
		{
			name: "popup without window",
			fed:  okFed,
			cities: map[string]string{"a": `[city]
domain = "a.example"
kind = "popup"
`},
			want: "cities/a.toml:3: a popup city needs [city.window] with opens and closes",
		},
		{
			name: "window reversed",
			fed:  okFed,
			cities: map[string]string{"a": `[city]
domain = "a.example"
kind = "popup"
window = { opens = "2027-03-01", closes = "2027-02-01" }
`},
			want: `cities/a.toml:4: window.closes (2027-02-01) is before window.opens (2027-03-01)`,
		},
		{
			name: "reserved tag prefix",
			fed:  okFed,
			cities: map[string]string{"a": `[city]
domain = "a.example"
[machines.one]
tags = ["city-b"]
`},
			want: "cities/a.toml:3: machines.one.tags: (city-b) uses the reserved prefix city-",
		},
		{
			name: "hostname collision across cities",
			fed:  okFed,
			cities: map[string]string{
				"a": "[city]\ndomain = \"a.example\"\n[machines.m]\n[blocks.portal]\nhostname = \"same.example\"\n",
				"b": "[city]\ndomain = \"b.example\"\n[machines.m]\n[blocks.portal]\nhostname = \"same.example\"\n",
			},
			want: "cities/b.toml:4: blocks.portal.hostname (same.example) is already served by a/blocks.portal",
		},
		{
			name: "port collision on one machine",
			fed:  okFed,
			cities: map[string]string{"a": `[city]
domain = "a.example"
[machines.m]
[blocks.pds]
[blocks.app.x]
image = "x"
port = 3000
`},
			want: "cities/a.toml:5: blocks.app.x: port 3000 on machine (m) is already used by blocks.pds",
		},
		{
			name: "plc in a city",
			fed:  okFed,
			cities: map[string]string{"a": `[city]
domain = "a.example"
[machines.m]
[blocks.plc]
image = "x"
`},
			want: "cities/a.toml:4: plc is a federation service, declare it under [commons.blocks.plc] in cclan.toml",
		},
		{
			name: "file name mismatch",
			fed:  okFed,
			cities: map[string]string{"a": `[city]
name = "b"
domain = "a.example"
`},
			want: "cities/a.toml:2: city.name (b) must match the file name (a.toml)",
		},
		{
			name: "ecdsa key cannot be an age recipient",
			fed:  okFed,
			cities: map[string]string{"a": `[city]
domain = "a.example"
[[stewards]]
name = "x"
ssh = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTY= x"
`},
			want: "cities/a.toml:3: stewards[0] (x): age only accepts ssh-ed25519 or ssh-rsa keys as recipients, add an age key",
		},
		{
			name: "app env and secrets clash",
			fed:  okFed,
			cities: map[string]string{"a": `[city]
domain = "a.example"
[machines.m]
[blocks.app.x]
image = "x"
secrets = ["TOKEN"]
env = { TOKEN = "1" }
`},
			want: "cities/a.toml:4: blocks.app.x: (TOKEN) is set in both env and secrets",
		},
		{
			name:   "no operators",
			fed:    "[federation]\nname = \"zu\"\ndomain = \"zu.example\"\n",
			cities: nil,
			want:   "cclan.toml: at least one [[operators]] entry is required, otherwise nobody can deploy or decrypt anything",
		},
		{
			name:   "toml syntax error",
			fed:    okFed,
			cities: map[string]string{"a": "[city]\ndomain = a.example\n"},
			want:   `cities/a.toml:2: invalid value "a.example" (strings must be quoted)`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := problems(t, fixture(t, c.fed, c.cities))
			if !contains(got, c.want) {
				t.Fatalf("missing problem\nwant: %s\n got:\n  %s", c.want, strings.Join(got, "\n  "))
			}
		})
	}
}

func TestFind(t *testing.T) {
	dir := fixture(t, okFed, nil)
	deep := filepath.Join(dir, "cities", "x", "y")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Find(deep)
	if err != nil || got != dir {
		t.Fatalf("Find = %q, %v; want %q", got, err, dir)
	}
	if _, err := Find(t.TempDir()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Find in empty dir = %v", err)
	}
}
