//go:build !js

package cli

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	// data-t="key", data-t-title="key" and the like in the markup, and
	// setAttribute("data-t-title", "key") in the script
	reLangMarkup = regexp.MustCompile(`data-t(?:-[a-z-]+)?(?:="|", ")([a-z0-9.]+)"`)
	// t("key", "English") and tr("key", "English") in the script; keys
	// written by the script always have a dot
	reLangCall = regexp.MustCompile(`\btr?\("([a-z0-9]+\.[a-z0-9.]+)", `)
	// a language's table opens with "zh-CN": { on a line of its own
	reLangOpen = regexp.MustCompile(`^\s*"([A-Za-z-]+)": \{$`)
	reLangKey  = regexp.MustCompile(`^\s*"([a-z0-9.]+)": "`)
)

// Every text the two pages mark for translation is in every language's
// table, and a table holds nothing the page no longer uses: a text added in
// English only, or a key left behind, fails here and not in front of a reader.
func TestPageLanguages(t *testing.T) {
	for _, name := range []string{"web/index.html", "web/home/index.html"} {
		data, err := webFiles.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		page := string(data)

		used := map[string]bool{}
		for _, re := range []*regexp.Regexp{reLangMarkup, reLangCall} {
			for _, m := range re.FindAllStringSubmatch(page, -1) {
				used[m[1]] = true
			}
		}
		if len(used) < 40 {
			t.Fatalf("%s: found only %d translation keys; the page marks its texts with data-t", name, len(used))
		}

		tables := map[string]map[string]bool{}
		lang := ""
		for _, line := range strings.Split(page, "\n") {
			if m := reLangOpen.FindStringSubmatch(line); m != nil {
				lang = m[1]
				tables[lang] = map[string]bool{}
			} else if strings.TrimSpace(line) == "}," || strings.TrimSpace(line) == "}" {
				lang = ""
			} else if m := reLangKey.FindStringSubmatch(line); m != nil && lang != "" {
				tables[lang][m[1]] = true
			}
		}
		if len(tables) == 0 {
			t.Fatalf("%s: no language table besides English", name)
		}
		for lang, have := range tables {
			var missing, extra []string
			for k := range used {
				if !have[k] {
					missing = append(missing, k)
				}
			}
			for k := range have {
				if !used[k] {
					extra = append(extra, k)
				}
			}
			sort.Strings(missing)
			sort.Strings(extra)
			if len(missing) > 0 {
				t.Errorf("%s: %s has no text for %s", name, lang, strings.Join(missing, ", "))
			}
			if len(extra) > 0 {
				t.Errorf("%s: %s has texts the page does not use: %s", name, lang, strings.Join(extra, ", "))
			}
		}
	}
}
