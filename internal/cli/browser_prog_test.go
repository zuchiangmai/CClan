package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func browserRun(t *testing.T, dir, name string, args ...string) (string, string, int) {
	t.Helper()
	t.Setenv("NO_COLOR", "1")
	var out, errb bytes.Buffer
	code := BrowserProgram(dir, name, args, &out, &errb)
	return out.String(), errb.String(), code
}

func TestBrowserClan(t *testing.T) {
	e := newEnv(t)
	sub := filepath.Join(e.dir, "cities")

	out, errOut, code := browserRun(t, sub, "clan", "machines", "list")
	if code != 0 || out != "chiangmai-node\nzuzalu-hub\nzuzalu-sg1\n" || !strings.Contains(errOut, "cclan/clan.json") {
		t.Fatalf("machines list: %d %q %q", code, out, errOut)
	}
	if out, _, _ = browserRun(t, e.dir, "clan", "machines", "list", "--tags", "cclan-node", "provider-vultr"); out != "zuzalu-sg1\n" {
		t.Fatalf("--tags: %q", out)
	}
	if out, _, _ = browserRun(t, e.dir, "clan", "show"); !strings.HasPrefix(out, "Name: zuzalu\nDescription: ") {
		t.Fatalf("show: %q", out)
	}

	// vars: the names under vars/ decide, never a value
	out, _, code = browserRun(t, e.dir, "clan", "vars", "check", "zuzalu-sg1")
	mustContain(t, out, "pol-tokyo-keys  missing", "DEEPSEEK_API_KEY", "cclan up tokyo --write")
	if code != exitProblem {
		t.Fatalf("vars check with missing vars: %d", code)
	}
	for _, g := range []string{"pol-tokyo-keys", "pol-lanna-keys"} {
		if err := os.MkdirAll(filepath.Join(e.dir, "vars", "per-machine", "zuzalu-sg1", g), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	out, _, code = browserRun(t, e.dir, "clan", "vars", "check", "zuzalu-sg1")
	if code != 0 || strings.Contains(out, "missing") || !strings.Contains(out, "pol-tokyo-keys  in clan vars") {
		t.Fatalf("vars check: %d %s", code, out)
	}
	if _, _, code = browserRun(t, e.dir, "clan", "vars", "list", "chiangmai-node"); code != 0 {
		t.Fatalf("vars list lists, whatever is missing: %d", code)
	}
	if _, errOut, code = browserRun(t, e.dir, "clan", "vars", "check", "nowhere"); code != 1 || !strings.Contains(errOut, "zuzalu-hub") {
		t.Fatalf("unknown machine: %d %s", code, errOut)
	}

	// what needs Nix, keys or machines says where it runs
	out, _, code = browserRun(t, e.dir, "clan", "machines", "update", "zuzalu-sg1")
	if code != exitProblem || !strings.Contains(out, "nix develop -c cclan up lanna --write\n    nix develop -c cclan up tokyo --write") {
		t.Fatalf("update: %d %s", code, out)
	}
	if _, errOut, code = browserRun(t, e.dir, "clan", "vars", "get", "zuzalu-sg1", "pol-tokyo-keys/env"); code != exitProblem || !strings.Contains(errOut, "never come to the browser") {
		t.Fatalf("vars get: %d %s", code, errOut)
	}
	if _, _, code = browserRun(t, e.dir, "clan", "bogus"); code != exitUsage {
		t.Fatalf("bogus: %d", code)
	}
	if out, _, code = browserRun(t, e.dir, "clan", "--help"); code != 0 || !strings.Contains(out, "clan machines list") {
		t.Fatalf("help: %d %s", code, out)
	}
}

func TestBrowserNix(t *testing.T) {
	e := newEnv(t)
	// the example has the template's flake, unlocked
	out, _, code := browserRun(t, e.dir, "nix", "flake", "metadata")
	mustContain(t, out, "not locked yet", "├───clan-core: https://git.clan.lol/clan/clan-core/archive/main.tar.gz", "└───pol: github:zuchiangmai/pol")
	if code != 0 {
		t.Fatal(code)
	}
	if err := os.Remove(filepath.Join(e.dir, "flake.nix")); err != nil {
		t.Fatal(err)
	}
	if _, errOut, code := browserRun(t, e.dir, "nix", "flake", "metadata"); code != 1 || !strings.Contains(errOut, "no flake.nix") {
		t.Fatalf("no flake: %d %s", code, errOut)
	}
	flake := "{\n  description = \"A CClan federation\";\n  inputs = {\n    clan-core.url = \"https://git.clan.lol/clan/clan-core/archive/main.tar.gz\";\n    cclan.url = \"github:zuchiangmai/CClan\";\n  };\n}\n"
	if err := os.WriteFile(filepath.Join(e.dir, "flake.nix"), []byte(flake), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code = browserRun(t, e.dir, "nix", "flake", "metadata")
	if code != 0 {
		t.Fatal(code)
	}
	mustContain(t, out, "Description:  A CClan federation", "not locked yet", "├───clan-core: https://git.clan.lol/clan/clan-core/archive/main.tar.gz", "└───cclan: github:zuchiangmai/CClan")

	// a lock as nix writes it, with an input that follows another
	lock := `{"nodes":{"cclan":{"inputs":{"nixpkgs":["nixpkgs"]},"locked":{"lastModified":1796087880,"owner":"zuchiangmai","repo":"CClan","rev":"d0f3adce353270d34aa371ef45b36613275be138","type":"github"}},` +
		`"nixpkgs":{"locked":{"lastModified":1796087880,"narHash":"sha256-P2MPChVGraSc3Lt8RCUpTwu07reSinLxqmVV/rzq2io=","owner":"NixOS","repo":"nixpkgs","rev":"c555305170f8bdcc9d420912c04cdf3d6d61d08c","type":"github"}},` +
		`"root":{"inputs":{"cclan":"cclan","nixpkgs":"nixpkgs"}}},"root":"root","version":7}`
	if err := os.WriteFile(filepath.Join(e.dir, "flake.lock"), []byte(lock), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, _ = browserRun(t, e.dir, "nix", "flake", "metadata")
	mustContain(t, out, "├───cclan: github:zuchiangmai/CClan/d0f3adce353270d34aa371ef45b36613275be138 (2026-12-01)",
		"│   └───nixpkgs follows input 'nixpkgs'", "└───nixpkgs: github:NixOS/nixpkgs/c555305170f8bdcc9d420912c04cdf3d6d61d08c (2026-12-01)")

	if out, _, code = browserRun(t, e.dir, "nix", "build", ".#cclan"); code != exitProblem || !strings.Contains(out, "evaluates and builds with Nix") {
		t.Fatalf("build: %d %s", code, out)
	}
}
