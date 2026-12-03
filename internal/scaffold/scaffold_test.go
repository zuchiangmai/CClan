package scaffold

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zuchiangmai/cclan/internal/compile"
	"github.com/zuchiangmai/cclan/internal/spec"
	"github.com/zuchiangmai/cclan/internal/toml"
)

var update = flag.Bool("update", false, "rewrite the template's generated files")

// The template ships a cclan/ that matches its cclan.toml, so a federation
// made with `nix flake init -t github:zuchiangmai/CClan` evaluates at once.
func TestTemplateGeneratedFiles(t *testing.T) {
	repo, err := spec.Load("federation")
	if err != nil {
		t.Fatalf("template is not valid:\n%v", err)
	}
	a, err := compile.Compile(repo)
	if err != nil {
		t.Fatal(err)
	}
	files, err := a.Files()
	if err != nil {
		t.Fatal(err)
	}
	for rel, want := range files {
		p := filepath.Join("federation", rel)
		if *update {
			if err := os.WriteFile(p, want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(p)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s is stale, run `go test ./internal/scaffold -update`", p)
		}
	}
}

func TestInitFiles(t *testing.T) {
	files, err := InitFiles(InitOptions{Name: "zu", Display: "Zu \"Villages\"", Domain: "zu.example", Operator: "kurt", SSH: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDqU/30+TJiydSPzhelWbbqRx3Kawfs866c9xv4q7lTQ k@x"})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"flake.nix", "clan.nix", "cclan.toml", "cities/.gitkeep", "cclan/clan.json", ".envrc"} {
		if _, ok := files[f]; !ok {
			t.Errorf("missing %s", f)
		}
	}
	fed, err := spec.ParseFederation("cclan.toml", files["cclan.toml"])
	if err != nil {
		t.Fatalf("personalised cclan.toml invalid: %v\n%s", err, files["cclan.toml"])
	}
	if fed.Name != "zu" || fed.Display != `Zu "Villages"` || fed.Domain != "zu.example" || fed.Operators[0].Name != "kurt" || !strings.HasSuffix(fed.Operators[0].SSH, "k@x") {
		t.Fatalf("federation = %+v", fed)
	}
}

func TestCity(t *testing.T) {
	data, err := City(CityOptions{
		Name: "lanna", Kind: "popup", Opens: "2027-01-10", Closes: "2027-03-10",
		Display: `Zu "Lanna"`, Location: "Chiang Mai, TH", Lang: "th", Node: "sg1", Region: "sg",
		Plan: "custom", Apps: []string{"garden", "events"}, Contact: "@lanna",
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := toml.Parse("lanna.toml", data)
	if err != nil {
		t.Fatalf("rendered city is not TOML: %v\n%s", err, data)
	}
	city := doc.Root["city"].(map[string]any)
	if city["display"] != `Zu "Lanna"` || city["window"].(map[string]any)["closes"] != "2027-03-10" || len(city["apps"].([]any)) != 2 {
		t.Fatalf("city = %#v", city)
	}
	if h := doc.Root["hosting"].(map[string]any); h["mode"] != "shared" || h["node"] != "sg1" {
		t.Fatalf("hosting = %#v", h)
	}
	if city["admit"] != "manual" || city["coordinators"] != nil || city["services"] != nil {
		t.Fatalf("defaults = %#v", city)
	}
	data, _ = City(CityOptions{Name: "open", Node: "sg1", Admit: "open", Handles: true, Services: []string{"ai"}, Coordinators: []string{"did:zu:ewvi7nxzyoun6zhxrhs64oiz"}})
	if doc, err = toml.Parse("open.toml", data); err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	city = doc.Root["city"].(map[string]any)
	if city["admit"] != "open" || city["handles"] != true || len(city["services"].([]any)) != 1 || len(city["coordinators"].([]any)) != 1 {
		t.Fatalf("city = %#v", city)
	}
	// A dedicated city with a host gets a machine and a node.
	data, _ = City(CityOptions{Name: "own", Hosting: "dedicated", Host: "192.0.2.5", Steward: "carol", StewardSSH: "ssh-ed25519 AAAA carol"})
	doc, err = toml.Parse("own.toml", data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if _, ok := doc.Root["machines"].(map[string]any)["node"]; !ok {
		t.Fatalf("no machine:\n%s", data)
	}
	if _, ok := doc.Root["node"]; !ok {
		t.Fatalf("no [node]:\n%s", data)
	}
	// Without a host the machine is a comment.
	data, _ = City(CityOptions{Name: "own", Hosting: "dedicated"})
	if doc, err = toml.Parse("own.toml", data); err != nil || doc.Root["machines"] != nil {
		t.Fatalf("machines without a host:\n%s", data)
	}
}

func TestInitPol(t *testing.T) {
	files, err := InitFiles(InitOptions{Name: "zu", Domain: "zu.example", Pol: "git+file:///home/me/src/pol", Directory: "https://devplc.zuzalu.ink"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(files["flake.nix"]), `    pol.url = "git+file:///home/me/src/pol";`) {
		t.Fatalf("flake.nix:\n%s", files["flake.nix"])
	}
	fed, err := spec.ParseFederation("cclan.toml", files["cclan.toml"])
	if err != nil || fed.Pol.Directory != "https://devplc.zuzalu.ink" {
		t.Fatalf("directory = %+v, %v", fed.Pol, err)
	}
}

func TestQuote(t *testing.T) {
	for in, want := range map[string]string{`a"b`: `"a\"b"`, `c:\x`: `"c:\\x"`, "tab\t": `"tab\t"`, "bell\a": `"bell\u0007"`} {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, want %s", in, got, want)
		}
	}
}

// The example federation is a federation repository like any other: its flake
// and clan.nix are the template's, so what the browser's `nix flake metadata`
// shows on the published site is what `cclan init` writes.
func TestExampleFlakeIsTheTemplate(t *testing.T) {
	for _, f := range []string{"flake.nix", "clan.nix"} {
		want, err := os.ReadFile(filepath.Join("federation", f))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join("..", "..", "examples", "zuzalu", f))
		if err != nil || string(got) != string(want) {
			t.Errorf("examples/zuzalu/%s is not internal/scaffold/federation/%s: cp it over", f, f)
		}
	}
}
