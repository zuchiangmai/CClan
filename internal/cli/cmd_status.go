package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kurtpan666/cclan/internal/clan"
	"github.com/kurtpan666/cclan/internal/compile"
	"github.com/kurtpan666/cclan/internal/probe"
	"github.com/kurtpan666/cclan/internal/spec"
)

var statusCmd = &command{
	name:    "status",
	args:    "[city...]",
	summary: "Asks every node, city and endpoint how it is, over HTTPS",
	about: "Nodes answer /_node: which serve.py runs (compared with the sibian-os revision the\n" +
		"flake pins, when sibian.checkout is set), how long it has been up, how big its log\n" +
		"is and how many witnesses it has; /log/key, whether its log is the one clan vars\n" +
		"hold; /log/checkpoint, how many of them really cosigned its latest checkpoint.\n" +
		"Each city's domain answers /hub/_door: is it the city recorded in its file.\n" +
		"Certificates under 14 days are flagged. Exits non-zero when something fails, so it\n" +
		"can run from cron.",
	example: []string{"cclan status", "cclan status tokyo --json"},
	run:     runStatus,
}

// nodeInfo is the part of /_node cclan reads (server/node.py).
type nodeInfo struct {
	Code   string `json:"code"`
	Up     int64  `json:"up"`
	Keep   bool   `json:"keep"`
	Verify bool   `json:"verify"`
	Found  string `json:"found"`
	Log    struct {
		Origin    string `json:"origin"`
		Size      int64  `json:"size"`
		Quorum    int    `json:"quorum"`
		Witnesses int    `json:"witnesses"`
	} `json:"log"`
}

// doorInfo is the part of /hub/_door cclan reads (server/city.py, door_info).
type doorInfo struct {
	Here *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"here"`
	Home *struct {
		ID string `json:"id"`
	} `json:"home"`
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
	a, err := compile.Compile(repo)
	if err != nil {
		return err
	}
	want, rev, _ := expectedCode(c, repo)
	results := probe.Check(c.Context, c.HTTP, eps)

	var rows []statusRow
	failed := 0
	for _, r := range results {
		row := statusRow{Result: r, Check: r.Status}
		if r.Status == "ok" {
			switch r.Kind {
			case "node", "peer":
				row.Check, row.Note = checkNode(c, repo, a, r, want)
			case "city":
				row.Check, row.Note = checkCity(repo, r)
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
		if want != "" {
			u.Println(u.Dim(fmt.Sprintf("sibian-os %s, serve.py code %s", short(rev), want)))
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

// checkNode reads /_node and /log/key: the code it runs, its log, its
// witnesses, and whether its log key is the one clan vars published.
func checkNode(c *Ctx, repo *spec.Repo, a *compile.Artifacts, r probe.Result, want string) (string, string) {
	var info nodeInfo
	if json.Unmarshal(r.Body, &info) != nil {
		return "fail", "/_node is not a sibian node's answer"
	}
	var notes []string
	status := "ok"
	if info.Code != "" {
		switch {
		case want == "":
			notes = append(notes, "code "+info.Code)
		case info.Code == want:
			notes = append(notes, "code same")
		default:
			notes = append(notes, "code "+info.Code+" ≠ "+want)
			status = "stale"
		}
	}
	notes = append(notes, "up "+(time.Duration(info.Up)*time.Second).Round(time.Minute).String())
	notes = append(notes, fmt.Sprintf("log %d", info.Log.Size))
	if !info.Keep || !info.Verify {
		notes = append(notes, "not keeping data")
		status = "fail"
	}
	if r.Kind == "node" {
		n := repo.Node(r.Name)
		if m := n.Host(); m != nil {
			s := obj(a.Clan, "inventory", "instances", "cclan-sibian", "roles", "node", "machines", m.ID, "settings")
			ws, _ := s["witnesses"].([]any)
			got := fmt.Sprintf("witnesses %d/%d", info.Log.Witnesses, len(ws))
			if info.Log.Witnesses < len(ws) && status == "ok" {
				status = "warn"
			}
			notes = append(notes, got)
			// Configured is not cosigned: the latest checkpoint with enough
			// cosignatures says whether the other nodes really witness it.
			if quorum := toInt(s["quorum"]); quorum > 0 {
				if text, err := getText(c, n.URL()+"/log/checkpoint?cosigned=1"); err == nil {
					k := cosignatures(text)
					notes = append(notes, fmt.Sprintf("cosigned %d/%d", k, quorum))
					if k < quorum && status == "ok" {
						status = "warn"
					}
				}
			}
			if k, ok := compile.NodeKeys(repo.Root, m.ID); ok {
				var key struct {
					Vkey string `json:"vkey"`
				}
				if getJSON(c, n.URL()+"/log/key", &key) == nil && key.Vkey != "" && key.Vkey != k.Log {
					notes = append(notes, "log key ≠ clan vars ("+keyID(key.Vkey)+" vs "+keyID(k.Log)+"), see `cclan node import`")
					status = "mismatch"
				}
			}
		}
	} else {
		notes = append(notes, fmt.Sprintf("witnesses %d", info.Log.Witnesses))
	}
	return status, strings.Join(notes, ", ")
}

// toInt reads a number from compiled settings or decoded JSON.
func toInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

// cosignatures counts the witnesses that cosigned a signed checkpoint: every
// signature line ("— <name> <signature>") but the log's own, which is the
// first one (C2SP signed-note, server/tlog.py).
func cosignatures(note string) int {
	_, sigs, ok := strings.Cut(note, "\n\n")
	if !ok {
		return 0
	}
	names := map[string]bool{}
	own := ""
	for _, line := range strings.Split(sigs, "\n") {
		rest, ok := strings.CutPrefix(line, "— ")
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(rest, " ")
		if own == "" {
			own = name
			continue
		}
		if name != own {
			names[name] = true
		}
	}
	return len(names)
}

func getText(c *Ctx, url string) (string, error) {
	req, err := http.NewRequestWithContext(c.Context, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "cclan")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", url, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return string(b), err
}

// checkCity reads the door of a city's domain: is it the recorded city?
func checkCity(repo *spec.Repo, r probe.Result) (string, string) {
	city := repo.City(r.Name)
	var d doorInfo
	if json.Unmarshal(r.Body, &d) != nil {
		return "fail", "/hub/_door is not a sibian node's answer"
	}
	here := ""
	if d.Here != nil {
		here = d.Here.ID
	} else if d.Home != nil && !city.Node.Shared() {
		here = d.Home.ID
	}
	switch {
	case city.ID == "" && here == "":
		return "ready", "not founded yet"
	case city.ID == "":
		return "warn", "answers as " + short(here) + ", record it: cclan city found " + city.Name + " --write"
	case here == "":
		return "warn", "founded; the founder sets Embassy › Settings › Server to " + city.URL()
	case here != city.ID:
		return "mismatch", "answers as " + short(here) + ", recorded " + short(city.ID)
	}
	return "live", "city " + short(city.ID)
}

func short(id string) string {
	if len(id) > 16 {
		return id[:16]
	}
	return id
}

// sibianCheckout is the local sibian-os checkout: sibian.checkout in
// cclan.toml (relative to the repo, ~ allowed) or $CCLAN_SIBIAN.
func sibianCheckout(c *Ctx, repo *spec.Repo) string {
	p := os.Getenv("CCLAN_SIBIAN")
	if p == "" {
		p = repo.Federation.Sibian.Checkout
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

// pinnedRev is the sibian-os revision flake.lock pins, or "".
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
	name, _ := lock.Nodes[lock.Root].Inputs[repo.Federation.Sibian.Input].(string)
	return lock.Nodes[name].Locked.Rev
}

// expectedCode computes what /_node's code should be for the pinned
// revision: the first 16 hex of SHA-256 over `sha256sum serve.py
// server/*.py` (server/node.py, code_rev), read from the checkout's git.
func expectedCode(c *Ctx, repo *spec.Repo) (string, string, error) {
	co := sibianCheckout(c, repo)
	if co == "" {
		return "", "", fmt.Errorf("no sibian checkout")
	}
	rev := pinnedRev(repo)
	if rev == "" {
		rev = "HEAD"
	}
	git := func(args ...string) ([]byte, error) {
		return c.Runner.Output(c.Context, clan.Cmd{Name: "git", Args: append([]string{"-C", co}, args...)})
	}
	if out, err := git("rev-parse", rev); err == nil {
		rev = strings.TrimSpace(string(out))
	}
	list, err := git("ls-tree", "--name-only", rev, "server/")
	if err != nil {
		return "", rev, err
	}
	var names []string
	for _, n := range strings.Split(strings.TrimSpace(string(list)), "\n") {
		if strings.HasSuffix(n, ".py") && !strings.Contains(strings.TrimPrefix(n, "server/"), "/") {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	names = append([]string{"serve.py"}, names...)
	var b strings.Builder
	for _, n := range names {
		data, err := git("show", rev+":"+n)
		if err != nil {
			return "", rev, err
		}
		sum := sha256.Sum256(data)
		b.WriteString(hex.EncodeToString(sum[:]) + "  " + n + "\n")
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])[:16], rev, nil
}

var auditCmd = &command{
	name:    "audit",
	args:    "[node...]",
	summary: "Verifies from here that no node lost or changed a record (sibian audit.py)",
	about: "Runs sibian-os's scripts/node/audit.py from your checkout against every node and\n" +
		"peer, with --tag polis:<city> for each founded city: the checkpoint signature, the\n" +
		"whole Merkle tree, every witness's cosignature, consistency with the last audit,\n" +
		"and that each city's records are all in the log. It trusts no node, cclan included.\n" +
		"Needs sibian.checkout (or $CCLAN_SIBIAN) and python3 with cryptography ($CCLAN_PYTHON).",
	example: []string{"cclan audit", "cclan audit sg1"},
	run: func(c *Ctx, _ *flag.FlagSet, args []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		co := sibianCheckout(c, repo)
		if co == "" {
			return fmt.Errorf("set sibian.checkout in cclan.toml (or $CCLAN_SIBIAN) to a sibian-os checkout")
		}
		python := os.Getenv("CCLAN_PYTHON")
		if python == "" {
			python = "python3"
		}
		type target struct {
			name, host string
			tags       []string
		}
		var targets []target
		pick := map[string]bool{}
		for _, a := range args {
			pick[a] = true
		}
		for _, n := range repo.Nodes() {
			if len(pick) > 0 && !pick[n.Name] {
				continue
			}
			t := target{name: n.Name, host: n.Domain}
			for _, city := range repo.CitiesOn(n) {
				if city.ID != "" {
					t.tags = append(t.tags, "polis:"+city.ID[:16])
				}
			}
			targets = append(targets, t)
		}
		for _, p := range repo.Federation.Peers {
			if len(pick) == 0 || pick[p.Name] {
				targets = append(targets, target{name: p.Name, host: strings.TrimPrefix(p.URL, "https://")})
			}
		}
		if len(targets) == 0 {
			return fmt.Errorf("no node named %s; nodes: %s", strings.Join(args, ", "), nodeList(repo))
		}
		u := c.UI
		failed := 0
		for _, t := range targets {
			cmdArgs := []string{filepath.Join(co, "scripts", "node", "audit.py"), t.host}
			for _, tag := range t.tags {
				cmdArgs = append(cmdArgs, "--tag", tag)
			}
			cmd := clan.Cmd{Name: python, Args: cmdArgs}
			u.Println()
			u.Printf("%s %s\n", u.Dim("("+t.name+")"), u.Cmd(cmd.String()))
			if err := c.Runner.Run(c.Context, cmd); err != nil {
				failed++
			}
		}
		if failed > 0 {
			return exitError{code: 1, msg: fmt.Sprintf("%d of %d nodes did not pass", failed, len(targets))}
		}
		u.Println()
		u.Println(u.Status("ok") + " " + strconv.Itoa(len(targets)) + " nodes audited")
		return nil
	},
}

var dnsCmd = &command{
	name:    "dns",
	args:    "[city...]",
	summary: "Lists the records every public name needs, and what resolves today",
	about: "The same records as cclan/dns.txt, each looked up live: ok, missing or mismatch.\n" +
		"A city's domain and aliases point at the machine of its node. --zone prints them\n" +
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
