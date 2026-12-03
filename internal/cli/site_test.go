package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestSite(t *testing.T) {
	if !hasWasm() {
		t.Skip("no WebAssembly build: go generate ./internal/cli")
	}
	e := newEnv(t)
	out := filepath.Join(t.TempDir(), "site")

	// Without --write it shows the site and writes nothing.
	stdout, errOut, code := e.run("site", out)
	if code != 0 {
		t.Fatalf("%d %s", code, errOut)
	}
	mustContain(t, stdout, "app/cclan.wasm.gz", "cclan.html", "home/terminal.webp", "sw.js", "seed.json", "1 organizer contact(s)", "NOTICE")
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("the preview wrote %s", out)
	}

	if _, errOut, code = e.run("site", out, "--write"); code != 0 {
		t.Fatalf("%d %s", code, errOut)
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for _, page := range []string{"index.html", "cclan.html"} {
		if !strings.Contains(read(page), `http-equiv="Content-Security-Policy"`) {
			t.Fatalf("%s has no CSP", page)
		}
	}
	if !strings.Contains(read("cclan.html"), `<meta name="cclan-site"`) {
		t.Fatal("the terminal does not know it is a static site")
	}
	// the home page leads to the terminal, and every picture it shows is there
	home := read("index.html")
	mustContain(t, home, `href="cclan.html"`, `register("sw.js")`)
	for _, m := range regexp.MustCompile(`src="(home/[^"]+)"`).FindAllStringSubmatch(home, -1) {
		if read(m[1])[:4] != "RIFF" {
			t.Errorf("%s is not a picture", m[1])
		}
	}
	var seed struct {
		Root  string            `json:"root"`
		Files map[string]string `json:"files"`
	}
	if err := json.Unmarshal([]byte(read("seed.json")), &seed); err != nil {
		t.Fatal(err)
	}
	if seed.Root != "/zuzalu" || !strings.Contains(seed.Files["cities/tokyo.toml"], `display = "Zuzalu Tokyo"`) {
		t.Fatalf("seed: %s, %d files", seed.Root, len(seed.Files))
	}
	for name, data := range seed.Files {
		if strings.Contains(data, "@zutokyo") || strings.HasPrefix(name, "vars/") {
			t.Errorf("the public seed has %s with what operators keep", name)
		}
	}
	sw := read("sw.js")
	for _, f := range []string{`"./"`, `"index.html"`, `"cclan.html"`, `"home/clan.webp"`, `"seed.json"`, `"app/cclan.wasm.gz"`, `"app/worker.js"`} {
		if !strings.Contains(sw, f) {
			t.Errorf("sw.js does not keep %s", f)
		}
	}
	if read("app/cclan.wasm.gz")[:2] != "\x1f\x8b" {
		t.Fatal("the WebAssembly is not gzip")
	}

	// A new example is a new service worker; the same one is the same.
	again := filepath.Join(t.TempDir(), "again")
	e.run("site", again, "--write")
	if b, _ := os.ReadFile(filepath.Join(again, "sw.js")); string(b) != sw {
		t.Fatal("the same site has another service worker")
	}
	empty := filepath.Join(t.TempDir(), "empty")
	if _, errOut, code = e.run("site", empty, "--empty", "--write"); code != 0 {
		t.Fatalf("%d %s", code, errOut)
	}
	if b, _ := os.ReadFile(filepath.Join(empty, "sw.js")); string(b) == sw {
		t.Fatal("another site has the same service worker")
	}
	if b, _ := os.ReadFile(filepath.Join(empty, "seed.json")); string(b) != `{"root":"/federation","files":{}}` {
		t.Fatalf("empty seed: %s", b)
	}

	// Never into a federation, and never itself into its seed.
	if _, errOut, code = e.run("site", ".", "--write"); code == 0 || !strings.Contains(errOut, "directory of its own") {
		t.Fatalf("wrote a site over the federation: %d %s", code, errOut)
	}
	if _, _, code = e.run("site", "_site", "--write"); code != 0 {
		t.Fatal(code)
	}
	if _, _, code = e.run("site", "_site", "--write"); code != 0 {
		t.Fatal(code)
	}
	if b, _ := os.ReadFile(filepath.Join(e.dir, "_site", "seed.json")); strings.Contains(string(b), `"_site/`) {
		t.Fatal("the site is in its own seed")
	}
}
