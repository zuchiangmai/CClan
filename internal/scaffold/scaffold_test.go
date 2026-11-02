package scaffold

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kurtpan666/cclan/internal/compile"
	"github.com/kurtpan666/cclan/internal/spec"
	"github.com/kurtpan666/cclan/internal/toml"
)

var update = flag.Bool("update", false, "rewrite the template's generated files")

// The template ships a cclan/ that matches its cclan.toml, so a federation
// made with `nix flake init -t github:kurtpan666/cclan` evaluates at once.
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
		Name: "lanna", Domain: "lanna.zu.example", Kind: "popup", Opens: "2027-01-10", Closes: "2027-03-10",
		Display: `Zu "Lanna"`, Location: "Chiang Mai, TH", Locales: []string{"en", "th"},
		Steward: "carol", StewardSSH: "ssh-ed25519 AAAA carol", Host: "192.0.2.5", Provider: "vultr",
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := toml.Parse("lanna.toml", data)
	if err != nil {
		t.Fatalf("rendered city is not TOML: %v\n%s", err, data)
	}
	city := doc.Root["city"].(map[string]any)
	if city["display"] != `Zu "Lanna"` || city["window"].(map[string]any)["closes"] != "2027-03-10" {
		t.Fatalf("city = %#v", city)
	}
	if _, ok := doc.Root["blocks"].(map[string]any)["pds"]; !ok {
		t.Fatal("a city with a host gets a pds")
	}
	// Without a host everything below the city is commented out.
	data, _ = City(CityOptions{Name: "x", Domain: "x.example"})
	doc, err = toml.Parse("x.toml", data)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := doc.Root["machines"]; ok {
		t.Fatalf("machines without a host:\n%s", data)
	}
}

func TestQuote(t *testing.T) {
	for in, want := range map[string]string{`a"b`: `"a\"b"`, `c:\x`: `"c:\\x"`, "tab\t": `"tab\t"`, "bell\a": `"bell\u0007"`} {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, want %s", in, got, want)
		}
	}
}
