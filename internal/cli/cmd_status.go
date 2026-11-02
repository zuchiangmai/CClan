package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kurtpan666/cclan/internal/clan"
	"github.com/kurtpan666/cclan/internal/compile"
	"github.com/kurtpan666/cclan/internal/probe"
)

var statusCmd = &command{
	name:    "status",
	args:    "[city...]",
	summary: "Probes every public endpoint over HTTPS",
	about: "Checks the portal, the PDS (/xrpc/_health), the PLC directory (/_health) and every\n" +
		"app's health path, and how many days their certificates have left. Exits non-zero\n" +
		"when an endpoint fails, so it can run from cron.",
	example: []string{"cclan status", "cclan status 4seas --json"},
	run: func(c *Ctx, _ *flag.FlagSet, args []string) error {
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
			c.UI.Println("no public endpoints declared")
			return nil
		}
		results := probe.Check(c.Context, c.HTTP, eps)
		failed := 0
		for _, r := range results {
			if r.Status != "ok" {
				failed++
			}
		}
		if c.JSON {
			if err := c.UI.JSON(results); err != nil {
				return err
			}
		} else {
			u := c.UI
			var rows [][]string
			for _, r := range results {
				code, lat, tls := "-", "-", "-"
				if r.Code != 0 {
					code = strconv.Itoa(r.Code)
					lat = fmt.Sprintf("%dms", r.Latency.Milliseconds())
				}
				if d, ok := r.TLSDays(c.Now); ok {
					tls = fmt.Sprintf("%dd", d)
					if d < 14 {
						tls = u.Status("warn") + " " + tls
					}
				}
				rows = append(rows, []string{r.Owner, r.What, r.URL, u.Status(r.Status), code, lat, tls, r.Detail})
			}
			u.Table([]string{"Owner", "Block", "URL", "Status", "Code", "Latency", "TLS", "Detail"}, rows)
		}
		if failed > 0 {
			return exitError{code: 1, msg: fmt.Sprintf("%d of %d endpoints failing", failed, len(results))}
		}
		return nil
	},
}

var dnsCmd = &command{
	name:    "dns",
	args:    "[city...]",
	summary: "Lists the records every public name needs, and what resolves today",
	about: "The same records as cclan/dns.txt, each looked up live: ok, missing or mismatch.\n" +
		"Wildcards (handles) are checked through a random label. --zone prints them as a\n" +
		"zone file to paste into a DNS provider.",
	example: []string{"cclan dns 4seas", "cclan dns --zone"},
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

var inviteCmd = &command{
	name:    "invite",
	args:    "{city}",
	summary: "Creates invite codes on the city's PDS",
	about: "Reads the PDS admin password with `clan vars get` (so only the city's stewards and\n" +
		"the operators can do it) and calls com.atproto.server.createInviteCodes.",
	example: []string{"cclan invite 4seas --count 10 --write"},
	write:   true,
	flags: func(fs *flag.FlagSet) {
		fs.Int("count", 1, "number of codes")
		fs.Int("uses", 1, "sign-ups each code allows")
	},
	run: func(c *Ctx, fs *flag.FlagSet, args []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		city, err := oneCity(repo, args, "cclan invite {city}")
		if err != nil {
			return err
		}
		p := city.Blocks.PDS
		if p == nil {
			return fmt.Errorf("(%s) has no pds block", city.Name)
		}
		count, _ := strconv.Atoi(fs.Lookup("count").Value.String())
		uses, _ := strconv.Atoi(fs.Lookup("uses").Value.String())
		if count < 1 || uses < 1 {
			return fmt.Errorf("--count and --uses must be at least 1")
		}
		machine := city.Machine(p.Machine).ID
		get := clan.VarsGet(machine, "cclan-pds", "admin-password")
		url := "https://" + p.Hostname + "/xrpc/com.atproto.server.createInviteCodes"
		u := c.UI
		if !c.Write {
			u.Printf("(%s) would create %s on %s\n", city.Name, plural(count, "invite code", "invite codes"), p.Hostname)
			u.Example(get.String(), "the PDS admin password")
			u.Example("POST "+url, fmt.Sprintf(`{"codeCount": %d, "useCount": %d}`, count, uses))
			u.Notice()
			return nil
		}
		var env []string
		if repo.Federation.Secrets.Store == "age" {
			env, _ = clan.AgeIdentityEnv(c.Home)
		}
		get.Env = env
		out, err := c.Runner.Output(c.Context, get)
		if err != nil {
			return err
		}
		password := strings.TrimSpace(string(out))
		body, _ := json.Marshal(map[string]int{"codeCount": count, "useCount": uses})
		req, err := http.NewRequestWithContext(c.Context, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.SetBasicAuth("admin", password)
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("(%s) %s: %s", p.Hostname, resp.Status, strings.TrimSpace(string(data)))
		}
		var res struct {
			Codes []struct {
				Codes []string `json:"codes"`
			} `json:"codes"`
		}
		if err := json.Unmarshal(data, &res); err != nil {
			return fmt.Errorf("(%s) unexpected answer: %w", p.Hostname, err)
		}
		var codes []string
		for _, a := range res.Codes {
			codes = append(codes, a.Codes...)
		}
		if c.JSON {
			return u.JSON(map[string]any{"city": city.Name, "pds": "https://" + p.Hostname, "codes": codes, "uses": uses})
		}
		for _, code := range codes {
			u.Println(code)
		}
		u.Println(u.Dim(fmt.Sprintf("# sign up at https://%s with a handle under %s, created %s", p.Hostname, p.Handles[0], c.Now.Format(time.DateOnly))))
		return nil
	},
}

var registryCmd = &command{
	name:    "registry",
	summary: "Prints the federation registry that the commons portal publishes",
	about: "The registry is served at /.well-known/cclan/registry.json on the commons portal.\n" +
		"Frontends list cities from it at sign-up; relays learn which PDS hosts to crawl.",
	run: func(c *Ctx, _ *flag.FlagSet, _ []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		return c.UI.JSON(compile.BuildRegistry(repo))
	},
}
