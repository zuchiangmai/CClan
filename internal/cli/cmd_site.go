package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	iofs "io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/zuchiangmai/cclan/internal/spec"
)

var siteCmd = &command{
	name:    "site",
	args:    "<dir>",
	summary: "Writes cclan for the browser as a static site: the terminal, the design form and this federation, offline",
	about: "Writes the page of `cclan web` with cclan itself as WebAssembly into dir, as\n" +
		"plain files for any static host (GitHub Pages, a bucket, a CDN, the federation's\n" +
		"own site). index.html introduces cclan, and its cclan button opens the terminal\n" +
		"and the form (cclan.html). The home page fetches cclan in the background, so the\n" +
		"terminal opens at once. A visitor's browser downloads everything once, about\n" +
		"4 MB; a service worker keeps it, so the next visit starts at once and works\n" +
		"offline. cclan runs there with --offline: organizers design cities, preview\n" +
		"them, write city files into the browser's storage and download the federation\n" +
		"as a .tar for an operator. Nothing deploys from it.\n\n" +
		"The site starts with this federation as its example (seed.json): everything\n" +
		"`cclan web` would give the operator's page, without .git and vars/, and\n" +
		"without the organizers' contacts (city.contact), which are for operators only.\n" +
		"Everything else in seed.json is public once the site is. --empty leaves the\n" +
		"federation out: visitors then open a folder or start with `cclan init`.",
	example: []string{
		"cclan site _site --write",
		"cclan -C examples/zuzalu site /tmp/site --write && python3 -m http.server -d /tmp/site",
		"cclan site _site --empty --write",
	},
	write: true,
	flags: func(fs *flag.FlagSet) {
		fs.Bool("empty", false, "no federation in the site: visitors open a folder or run cclan init")
	},
	run: runSite,
}

// contactLine is city.contact in a city file: for operators, never published.
var contactLine = regexp.MustCompile(`(?m)^[ \t]*contact[ \t]*=.*(\r?\n|$)`)

// siteCSP is webCSP for a page without a server: a <meta> cannot carry
// frame-ancestors, and the page needs nothing else from anywhere.
const siteCSP = "default-src 'none'; script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval'; worker-src 'self'; " +
	"style-src 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'"

func runSite(c *Ctx, fs *flag.FlagSet, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: cclan site <dir>")
	}
	if !hasWasm() {
		return errors.New("this cclan carries no WebAssembly: build it with `go generate ./internal/cli` first (the Nix package and the release binaries carry it)")
	}
	dir := args[0]
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(c.Dir, dir)
	}
	if _, err := os.Stat(filepath.Join(dir, spec.FederationFile)); err == nil {
		return fmt.Errorf("(%s) holds a %s: write the site into a directory of its own", dir, spec.FederationFile)
	}
	empty := fs.Lookup("empty").Value.String() == "true"

	seed := struct {
		Root  string            `json:"root"`
		Files map[string]string `json:"files"`
	}{Root: "/federation", Files: map[string]string{}}
	contacts := 0
	if !empty {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		t, err := (&webServer{root: repo.Root}).readTree()
		if err != nil {
			return err
		}
		seed.Root = "/" + repo.Federation.Name
		// a site written inside the federation is not part of its own example
		out, _ := filepath.Rel(repo.Root, dir)
		out = filepath.ToSlash(out) + "/"
		for name, data := range t.Files {
			if !strings.HasPrefix(out, "../") && strings.HasPrefix(name, out) {
				continue
			}
			if strings.HasPrefix(name, "cities/") && strings.HasSuffix(name, ".toml") {
				if n := len(contactLine.FindAllStringIndex(data, -1)); n > 0 {
					contacts += n
					data = contactLine.ReplaceAllString(data, "")
				}
			}
			seed.Files[name] = data
		}
	}
	seedJSON, err := json.Marshal(seed)
	if err != nil {
		return err
	}

	csp := `<meta http-equiv="Content-Security-Policy" content="` + siteCSP + `">`
	withMeta := func(name, meta string) ([]byte, error) {
		page, err := webFiles.ReadFile(name)
		if err != nil {
			return nil, err
		}
		return []byte(strings.Replace(string(page), `<meta charset="utf-8">`, `<meta charset="utf-8">`+"\n"+meta, 1)), nil
	}
	// the home page in front, and the terminal behind its cclan button;
	// cclan-site tells the terminal there is no server behind it to ask
	home, err := withMeta("web/home/index.html", csp)
	if err != nil {
		return err
	}
	page, err := withMeta("web/index.html", csp+"\n"+`<meta name="cclan-site" content="static">`)
	if err != nil {
		return err
	}
	files := map[string][]byte{
		"index.html": home,
		"cclan.html": page,
		"seed.json":  seedJSON,
		".nojekyll":  nil, // GitHub Pages: serve the files as they are
	}
	pictures, err := iofs.Glob(webFiles, "web/home/*.webp")
	if err != nil {
		return err
	}
	for _, p := range pictures {
		data, err := webFiles.ReadFile(p)
		if err != nil {
			return err
		}
		files["home/"+path.Base(p)] = data
	}
	for name := range webAssets {
		data, err := webFiles.ReadFile("web/" + name)
		if err != nil {
			return err
		}
		files["app/"+name] = data
	}
	files["sw.js"] = serviceWorker(files)

	var paths []string
	total := 0
	for p, data := range files {
		paths = append(paths, p)
		total += len(data)
	}
	sort.Strings(paths)
	u := c.UI
	var full []string
	for _, p := range paths {
		full = append(full, filepath.Join(dir, p))
	}
	c.Result("dir", dir)
	c.Result("files", full)
	c.Result("bytes", total)
	c.Result("federation", map[bool]string{true: "", false: seed.Root}[empty])
	c.Result("seed_files", len(seed.Files))
	c.Result("contacts_left_out", contacts)
	c.Result("written", c.Write)

	if empty {
		u.Printf("(%s) a site without a federation, %s:\n", dir, size(total))
	} else {
		u.Printf("(%s) a site with (%s) as its example, %d files of it, %s in all:\n", dir, strings.TrimPrefix(seed.Root, "/"), len(seed.Files), size(total))
	}
	for _, p := range paths {
		u.Printf("    %-22s %s\n", p, u.Dim(size(len(files[p]))))
	}
	if contacts > 0 {
		u.Println(u.Dim(fmt.Sprintf("left out: .git, vars/ and %d organizer contact(s) (city.contact); the rest of seed.json is public with the site", contacts)))
	} else if !empty {
		u.Println(u.Dim("left out: .git and vars/; the rest of seed.json is public with the site"))
	}
	if !c.Write {
		u.Notice()
		return nil
	}
	for _, p := range paths {
		if err := writeFile(dir, p, files[p]); err != nil {
			return err
		}
	}
	u.Println()
	u.Printf("site written to %s\n", dir)
	u.Println("serve it from any static host; to try it here:")
	u.Example("python3 -m http.server -d "+dir+" 8000", "http://localhost:8000")
	return nil
}

// serviceWorker keeps the site for offline use. Its name carries a hash of
// every file, so a new site replaces the old one on the visit after it.
func serviceWorker(files map[string][]byte) []byte {
	var names []string
	for n := range files {
		if n != ".nojekyll" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		fmt.Fprintf(h, "%s %d\n", n, len(files[n]))
		h.Write(files[n])
	}
	list, _ := json.Marshal(append([]string{"./"}, names...))
	return []byte(`// cclan's static site, kept by the browser: the first visit downloads it,
// later ones start from here, also offline. Written by cclan site.
const V = "cclan-` + hex.EncodeToString(h.Sum(nil)[:8]) + `";
const FILES = ` + string(list) + `;

self.addEventListener("install", (e) => {
  e.waitUntil(caches.open(V).then((c) => c.addAll(FILES)).then(() => self.skipWaiting()));
});

self.addEventListener("activate", (e) => {
  e.waitUntil(caches.keys()
    .then((ks) => Promise.all(ks.filter((k) => k.startsWith("cclan-") && k !== V).map((k) => caches.delete(k))))
    .then(() => self.clients.claim()));
});

self.addEventListener("fetch", (e) => {
  if (e.request.method !== "GET" || new URL(e.request.url).origin !== location.origin) return;
  e.respondWith(caches.open(V).then(async (c) => (await c.match(e.request, { ignoreSearch: true })) || fetch(e.request)));
});
`)
}

func size(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
