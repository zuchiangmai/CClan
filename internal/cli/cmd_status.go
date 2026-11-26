package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zuchiangmai/cclan/internal/compile"
	"github.com/zuchiangmai/cclan/internal/probe"
	"github.com/zuchiangmai/cclan/internal/spec"
)

var statusCmd = &command{
	name:    "status",
	args:    "[city...]",
	summary: "Asks every city, portal and app how it is, over HTTPS",
	about: "Each city's domain and aliases answer /.well-known/pol-city: which city DID its\n" +
		"pol host operates, compared with city.did in its file; /.well-known/zu-svc says\n" +
		"the host's services answer. The portal answers its registry. Certificates under\n" +
		"14 days are flagged. Exits non-zero when something fails, so it can run from cron.",
	example: []string{"cclan status", "cclan status tokyo --json"},
	run:     runStatus,
}

// cityCard is what a pol host answers at /.well-known/pol-city
// (packages/host/src/plugins/cities.ts).
type cityCard struct {
	DID    string `json:"did"`
	Name   string `json:"name"`
	Listed bool   `json:"listed"`
}

type statusRow struct {
	probe.Result
	Check string `json:"check"`
	Note  string `json:"note,omitempty"`
}

func runStatus(c *Ctx, _ *flag.FlagSet, args []string) error {
	repo, err := c.Repo()
	if err != nil {
		return err
	}
	sel, err := selectOwners(repo, args)
	if err != nil {
		return err
	}
	only := map[string]bool{}
	if len(args) > 0 {
		only = sel.labels()
	}
	eps := probe.Endpoints(repo, only)
	if len(eps) == 0 {
		c.UI.Println("nothing deployed to ask yet")
		return nil
	}
	results := probe.Check(c.Context, c.HTTP, eps)

	var rows []statusRow
	failed := 0
	for _, r := range results {
		row := statusRow{Result: r, Check: r.Status}
		if r.Status == "ok" {
			switch r.Kind {
			case "city":
				row.Check, row.Note = checkCity(repo, r)
			case "svc":
				row.Note = "answers"
			}
		} else {
			row.Note = r.Detail
		}
		if row.Check == "fail" || row.Check == "mismatch" {
			failed++
		}
		rows = append(rows, row)
	}
	if c.JSON {
		if err := c.UI.JSON(rows); err != nil {
			return err
		}
	} else {
		u := c.UI
		if rev := pinnedRev(repo); rev != "" {
			u.Println(u.Dim("pol " + short(rev) + " pinned in flake.lock"))
			u.Println()
		}
		var table [][]string
		for _, r := range rows {
			lat, tls := "-", "-"
			if r.Code != 0 {
				lat = fmt.Sprintf("%dms", r.Latency.Milliseconds())
			}
			if d, ok := r.TLSDays(c.Now); ok {
				tls = fmt.Sprintf("%dd", d)
				if d < 14 {
					tls = u.Status("warn") + " " + tls
				}
			}
			table = append(table, []string{r.Kind, r.Name, strings.TrimPrefix(r.URL, "https://"), u.Status(r.Check), lat, tls, r.Note})
		}
		u.Table([]string{"Kind", "Name", "URL", "Status", "Latency", "TLS", "Detail"}, table)
	}
	if failed > 0 {
		return exitError{code: 1, msg: fmt.Sprintf("%d of %d checks failing", failed, len(rows))}
	}
	return nil
}

// checkCity compares the city DID a domain answers with the one recorded.
func checkCity(repo *spec.Repo, r probe.Result) (string, string) {
	city := repo.City(r.Name)
	var card cityCard
	if json.Unmarshal(r.Body, &card) != nil || !spec.ValidDID(card.DID) {
		return "fail", "/.well-known/pol-city is not a pol V0.3 host's answer"
	}
	switch {
	case !city.Founded():
		return "warn", "operates " + card.DID + ", record it: cclan city found " + city.Name + " --write"
	case card.DID != city.DID:
		return "mismatch", "operates " + card.DID + ", recorded " + city.DID
	}
	note := card.DID
	if card.Name != "" && card.Name != city.Display {
		note += ", card name " + strconv.Quote(card.Name)
	}
	return "live", note
}

func short(id string) string {
	if len(id) > 16 {
		return id[:16]
	}
	return id
}

// polCheckout is the local pol checkout: pol.checkout in cclan.toml
// (relative to the repo, ~ allowed) or $CCLAN_POL.
func polCheckout(c *Ctx, repo *spec.Repo) string {
	p := os.Getenv("CCLAN_POL")
	if p == "" {
		p = repo.Federation.Pol.Checkout
	}
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "~/") {
		p = filepath.Join(c.Home, p[2:])
	} else if !filepath.IsAbs(p) {
		p = filepath.Join(repo.Root, p)
	}
	return p
}

// pinnedRev is the pol revision flake.lock pins, or "".
func pinnedRev(repo *spec.Repo) string {
	data, err := os.ReadFile(filepath.Join(repo.Root, "flake.lock"))
	if err != nil {
		return ""
	}
	var lock struct {
		Root  string `json:"root"`
		Nodes map[string]struct {
			Inputs map[string]any `json:"inputs"`
			Locked struct {
				Rev string `json:"rev"`
			} `json:"locked"`
		} `json:"nodes"`
	}
	if json.Unmarshal(data, &lock) != nil {
		return ""
	}
	name, _ := lock.Nodes[lock.Root].Inputs[repo.Federation.Pol.Input].(string)
	return lock.Nodes[name].Locked.Rev
}

var dnsCmd = &command{
	name:    "dns",
	args:    "[city...]",
	summary: "Lists the records every public name needs, and what resolves today",
	about: "The same records as cclan/dns.txt, each looked up live: ok, missing or mismatch.\n" +
		"A city's domain and aliases (and *.<domain> with handles) point at the machine of\n" +
		"its node. --zone prints them\n" +
		"as a zone file to paste into a DNS provider.",
	example: []string{"cclan dns tokyo", "cclan dns --zone"},
	flags: func(fs *flag.FlagSet) {
		fs.Bool("zone", false, "print the records as a zone file instead of checking them")
	},
	run: func(c *Ctx, fs *flag.FlagSet, args []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		sel, err := selectOwners(repo, args)
		if err != nil {
			return err
		}
		recs := compile.BuildDNS(repo)
		if len(args) > 0 {
			only := sel.labels()
			var kept []compile.Record
			for _, r := range recs {
				if only[r.Owner] {
					kept = append(kept, r)
				}
			}
			recs = kept
		}
		if fs.Lookup("zone").Value.String() == "true" {
			c.UI.Printf("%s", compile.RenderDNS(recs))
			return nil
		}
		results := probe.CheckDNS(c.Context, c.Resolver, recs)
		bad := 0
		for _, r := range results {
			if r.Status != "ok" {
				bad++
			}
		}
		if c.JSON {
			if err := c.UI.JSON(results); err != nil {
				return err
			}
		} else {
			var rows [][]string
			for _, r := range results {
				got := strings.Join(r.Got, " ")
				rows = append(rows, []string{r.Name, r.Type, r.Value, dash(got), c.UI.Status(r.Status), r.Purpose})
			}
			c.UI.Table([]string{"Name", "Type", "Want", "Got", "Status", "For"}, rows)
		}
		if bad > 0 {
			return exitError{code: 1, msg: fmt.Sprintf("%d of %d records missing or wrong", bad, len(results))}
		}
		return nil
	},
}

var registryCmd = &command{
	name:    "registry",
	summary: "Prints the federation registry that the portal publishes",
	about: "Served at /.well-known/cclan/registry.json on the portal. zuzalu.ink answers\n" +
		"/api/check from taken and reserved, and its progress page (/o/<id>) shows the\n" +
		"stage of the city whose order matches. Contacts and notes are not in it.",
	run: func(c *Ctx, _ *flag.FlagSet, _ []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		return c.UI.JSON(compile.BuildRegistry(repo))
	},
}
