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
	if fed.Name != "zuzalu" || fed.InfraDomain != "infra.zuzalu.ink" || fed.Sibian.Input != "sibian-os" || fed.Witness.Quorum != 1 {
		t.Fatalf("federation = %+v", fed)
	}
	if got := fed.Operators[0].Recipient(); !strings.HasPrefix(got, "ssh-ed25519 AAAA") || strings.HasSuffix(got, "@example") {
		t.Fatalf("recipient should be the bare ssh key, got %q", got)
	}
	if names := cityNames(repo.Cities); !reflect.DeepEqual(names, []string{"chiangmai", "lanna", "montenegro", "tokyo"}) {
		t.Fatalf("cities = %v", names)
	}
	sg1 := repo.Node("sg1")
	if sg1 == nil || !sg1.Shared() || sg1.Host().ID != "zuzalu-sg1" || sg1.Origin != "sg1.zuzalu.ink/log" || sg1.WitnessName() != "sg1.zuzalu.ink/witness" {
		t.Fatalf("sg1 = %+v", sg1)
	}
	if got := cityNames(repo.CitiesOn(sg1)); !reflect.DeepEqual(got, []string{"lanna", "tokyo"}) {
		t.Fatalf("cities on sg1 = %v (archived ones are off the node)", got)
	}
	tokyo := repo.City("tokyo")
	if tokyo.Domain != "tokyo.zuzalu.ink" || tokyo.Node != sg1 || tokyo.Plan != "gathering" || len(tokyo.Apps) != 8 {
		t.Fatalf("tokyo = %+v", tokyo)
	}
	cm := repo.City("chiangmai")
	if cm.Node == nil || cm.Node.Shared() || cm.Node.Domain != "zuchiangmai.com" || cm.Node.Origin != "sibian-os.exe.xyz/log" || cm.Node.Region != "th" {
		t.Fatalf("chiangmai node = %+v", cm.Node)
	}
	if cm.Plan != "village" || cm.Apps[0] != "garden" {
		t.Fatalf("plan apps = %v %v", cm.Plan, cm.Apps)
	}
	lanna := repo.City("lanna")
	if lanna.Plan != "custom" || lanna.Hosts()[0] != "lanna.zuzalu.ink" {
		t.Fatalf("lanna = %+v", lanna)
	}
	if p := fed.Peers[0]; p.Origin() != "localfirst-city.exe.xyz/log" {
		t.Fatalf("peer origin = %q", p.Origin())
	}
	if got := len(repo.Active()); got != 3 {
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

func TestPhasesAndStages(t *testing.T) {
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
	if got := repo.City("montenegro").Phase(time.Now()); got != PhaseArchived {
		t.Errorf("montenegro phase = %s", got)
	}
	none := func(string) bool { return false }
	all := func(string) bool { return true }
	if got := repo.City("tokyo").Stage(none); got != StageDeploying {
		t.Errorf("tokyo before install = %s", got)
	}
	if got := repo.City("tokyo").Stage(all); got != StageReady {
		t.Errorf("tokyo installed = %s", got)
	}
	if got := repo.City("chiangmai").Stage(all); got != StageLive {
		t.Errorf("chiangmai = %s", got)
	}
}

func TestCatalog(t *testing.T) {
	if PlanOf([]string{"garden", "events", "friends"}) != "minimal" || PlanOf([]string{"garden"}) != PlanCustom {
		t.Fatal("PlanOf")
	}
	if got := SortApps([]string{"friends", "zzz", "garden"}); !reflect.DeepEqual(got, []string{"garden", "friends", "zzz"}) {
		t.Fatalf("SortApps = %v", got)
	}
	if len(BaseApps()) != 6 {
		t.Fatalf("base apps = %v", BaseApps())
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

const okFed = `version = 2
[federation]
name = "zu"
domain = "zu.example"
reserved = ["www"]
[[operators]]
name = "ops"
ssh = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFCdwD3+NJpls+Qm127h++F43B4qg7wLkNUH4R1vwCLW ops"
[commons.machines.n1]
host = "192.0.2.1"
[nodes.n1]
`

// shared is the start of a valid city on node n1.
const shared = "version = 2\n[hosting]\nnode = \"n1\"\n[city]\n"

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
			name:   "unknown key with suggestion",
			fed:    okFed,
			cities: map[string]string{"abc": shared + "timezon = \"UTC\"\n"},
			want:   "cities/abc.toml:5: unknown key city.timezon, did you mean city.timezone?",
		},
		{
			name:   "subdomain rule",
			fed:    okFed,
			cities: map[string]string{"a": shared},
			want:   "cities/a.toml:4: city name (a) must be 3 to 30 lowercase letters, digits and single dashes, like a zuzalu.ink subdomain",
		},
		{
			name:   "reserved name",
			fed:    okFed,
			cities: map[string]string{"www": shared},
			want:   "cities/www.toml:4: city name (www) is in federation.reserved",
		},
		{
			name:   "shared city needs a node",
			fed:    okFed,
			cities: map[string]string{"abc": "version = 2\n[city]\n"},
			want:   "cities/abc.toml: hosting.node is required for a shared city: name one of the [nodes.*] in cclan.toml (n1)",
		},
		{
			name:   "unknown node",
			fed:    okFed,
			cities: map[string]string{"abc": strings.Replace(shared, "n1", "n9", 1)},
			want:   "cities/abc.toml:2: hosting.node (n9) is not a node in cclan.toml (n1)",
		},
		{
			name:   "unknown app",
			fed:    okFed,
			cities: map[string]string{"abc": shared + "apps = [\"garden\", \"pay\", \"passport\"]\n"},
			want:   "cities/abc.toml:5: city.apps: (pay) is planned and cannot be chosen yet",
		},
		{
			name:   "founder is an identity number",
			fed:    okFed,
			cities: map[string]string{"abc": shared + "founders = [\"733dcf\"]\n"},
			want:   "cities/abc.toml:5: city.founders: (733dcf) is not an identity number, 64 hex digits from Town hall › Identity",
		},
		{
			name: "domain collision",
			fed:  okFed,
			cities: map[string]string{
				"abc": shared + "domain = \"same.example\"\n",
				"abd": shared + "aliases = [\"same.example\"]\n",
			},
			want: "cities/abd.toml:5: city (abd) alias (same.example) is already served by city (abc)",
		},
		{
			name:   "city named like a node",
			fed:    strings.Replace(strings.Replace(okFed, "nodes.n1", "nodes.abc", 1), "commons.machines.n1", "commons.machines.abc", 1),
			cities: map[string]string{"abc": strings.Replace(shared, "n1", "abc", 1)},
			want:   "cities/abc.toml:4: city name (abc) is the name of a node, pick another subdomain",
		},
		{
			name:   "node needs a public host",
			fed:    strings.Replace(okFed, "host = \"192.0.2.1\"\n", "", 1),
			cities: nil,
			want:   "cclan.toml:10: nodes.n1 serves n1.zu.example, but machine (n1) has no public host",
		},
		{
			name:   "port taken by the node",
			fed:    okFed + "[commons.blocks.app.x]\nmachine = \"n1\"\nimage = \"x\"\nport = 8000\n",
			cities: nil,
			want:   "cclan.toml:12: blocks.app.x: port 8000 on machine zu-n1 is already used by nodes.n1 (serve.py)",
		},
		{
			name:   "ai allowlist needs a key",
			fed:    okFed + "ai = [\"*\"]\n",
			cities: nil,
			want:   "cclan.toml:11: nodes.n1.ai lets people use the node's AI key, add \"deepseek\" to nodes.n1.keys",
		},
		{
			name:   "dedicated city without node machine",
			fed:    okFed,
			cities: map[string]string{"abc": "version = 2\n[hosting]\nmode = \"dedicated\"\n[city]\n[machines.one]\nhost = \"192.0.2.5\"\n[machines.two]\nhost = \"192.0.2.6\"\n"},
			want:   "cities/abc.toml: node.machine is required when (abc) has more than one machine",
		},
		{
			name:   "peer with a bad key",
			fed:    okFed + "[peers.p]\nurl = \"https://p.example\"\nlog = \"x\"\nwitness = \"p.example/witness+00000000+BA==\"\n",
			cities: nil,
			want:   "cclan.toml:12: peers.p.log is not a log vkey; `cclan peer add https://p.example` copies it from /log/key",
		},
		{
			name:   "two logs, one origin",
			fed:    okFed + "log_origin = \"x.example/log\"\n[commons.machines.n2]\nhost = \"192.0.2.2\"\n[nodes.n2]\nlog_origin = \"x.example/log\"\n",
			cities: nil,
			want:   "cclan.toml:15: nodes.n2: log origin x.example/log is already the log of node (n1); every node keeps its own log",
		},
		{
			name:   "popup without window",
			fed:    okFed,
			cities: map[string]string{"abc": shared + "kind = \"popup\"\n"},
			want:   "cities/abc.toml:5: a popup city needs [city.window] with opens and closes",
		},
		{
			name:   "window reversed",
			fed:    okFed,
			cities: map[string]string{"abc": shared + "kind = \"popup\"\nwindow = { opens = \"2027-03-01\", closes = \"2027-02-01\" }\n"},
			want:   `cities/abc.toml:6: window.closes (2027-02-01) is before window.opens (2027-03-01)`,
		},
		{
			name:   "old pds block",
			fed:    okFed,
			cities: map[string]string{"abc": shared + "[blocks.pds]\n"},
			want:   "cities/abc.toml:5: blocks.pds is gone in spec version 2: cities run sibian-os nodes, see docs/spec.md",
		},
		{
			name:   "version 1",
			fed:    strings.Replace(okFed, "version = 2", "version = 1", 1),
			cities: nil,
			want:   "cclan.toml:1: spec version 1 described AT Protocol PDS cities; version 2 deploys sibian-os nodes, see docs/spec.md to migrate",
		},
		{
			name:   "file name mismatch",
			fed:    okFed,
			cities: map[string]string{"abc": shared + "name = \"abd\"\n"},
			want:   "cities/abc.toml:5: city.name (abd) must match the file name (abc.toml)",
		},
		{
			name:   "ecdsa key cannot be an age recipient",
			fed:    okFed,
			cities: map[string]string{"abc": shared + "[[stewards]]\nname = \"x\"\nssh = \"ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTY= x\"\n"},
			want:   "cities/abc.toml:5: stewards[0] (x): age only accepts ssh-ed25519 or ssh-rsa keys as recipients, add an age key",
		},
		{
			name:   "no operators",
			fed:    "version = 2\n[federation]\nname = \"zu\"\ndomain = \"zu.example\"\n",
			cities: nil,
			want:   "cclan.toml: at least one [[operators]] entry is required, otherwise nobody can deploy or decrypt anything",
		},
		{
			name:   "toml syntax error",
			fed:    okFed,
			cities: map[string]string{"abc": "[city]\ndomain = a.example\n"},
			want:   `cities/abc.toml:2: invalid value "a.example" (strings must be quoted)`,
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

func TestReservedNames(t *testing.T) {
	repo, err := Load(example)
	if err != nil {
		t.Fatal(err)
	}
	got := ReservedNames(repo.Federation)
	for _, want := range []string{"commons", "cclan", "nixos", "zuzalu", "www", "api"} {
		found := false
		for _, n := range got {
			found = found || n == want
		}
		if !found {
			t.Fatalf("ReservedNames lacks %q: %v", want, got)
		}
	}
	if !sortedStrings(got) {
		t.Fatalf("ReservedNames is not sorted: %v", got)
	}
}

func sortedStrings(s []string) bool {
	for i := 1; i < len(s); i++ {
		if s[i-1] >= s[i] {
			return false
		}
	}
	return true
}

func TestWarnings(t *testing.T) {
	dir := t.TempDir()
	if err := copyTree(example, dir); err != nil {
		t.Fatal(err)
	}
	repo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	// lanna and tokyo chose garden on sg1, which is no city's home.
	ws := repo.Warnings()
	if len(ws) != 2 || ws[0].File != "cities/lanna.toml" || ws[0].Line != 17 || !strings.Contains(ws[1].Msg, "(tokyo) has garden, but the shared node sg1 has no home city") {
		t.Fatalf("warnings = %v", ws)
	}
	// Making tokyo the node's home leaves lanna, and says whose node it is.
	p := filepath.Join(dir, FederationFile)
	data, _ := os.ReadFile(p)
	data = []byte(strings.Replace(string(data), "capacity = 20", "capacity = 20\nhome = \"tokyo\"", 1))
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if repo, err = Load(dir); err != nil {
		t.Fatal(err)
	}
	ws = repo.Warnings()
	if len(ws) != 1 || !strings.Contains(ws[0].Msg, "(lanna) has garden, but the shared node sg1 belongs to tokyo") {
		t.Fatalf("warnings with a home = %v", ws)
	}
}

func copyTree(src, dst string) error {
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
