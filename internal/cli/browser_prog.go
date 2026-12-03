package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/zuchiangmai/cclan/internal/spec"
	"github.com/zuchiangmai/cclan/internal/ui"
)

// BrowserProgram answers clan's and nix's reading commands where neither can
// run: in the browser, with no Nix, no keys and no machines. clan reads the
// federation from cclan/clan.json, which cclan compiles and clan.nix imports,
// so `clan machines list` here is what clan would list; nix's lock is
// flake.lock. Everything that builds, deploys or touches keys says where it
// runs instead, and how to get there. Nothing here reads a secret: the
// browser's copy of the repository has the names under vars/, never a value.
func BrowserProgram(dir, name string, args []string, stdout, stderr io.Writer) int {
	u := ui.New(stdout, stderr)
	p := &browserProg{u: u, dir: dir, out: stdout, err: stderr}
	var err error
	switch name {
	case "clan":
		err = p.clan(args)
	case "nix":
		err = p.nix(args)
	default:
		err = fmt.Errorf("%s does not run in the browser", name)
	}
	var ex exitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ex):
		if ex.msg != "" {
			fmt.Fprintln(stderr, u.Paint(ui.Orange, name+":")+" "+ex.msg)
		}
		return ex.code
	default:
		fmt.Fprintln(stderr, u.Paint(ui.Red, name+":")+" "+err.Error())
		return 1
	}
}

type browserProg struct {
	u        *ui.UI
	dir      string
	out, err io.Writer
	root     string
}

// whence says, once per command, where the answer comes from.
func (p *browserProg) whence(from string) {
	fmt.Fprintln(p.err, p.u.Dim("in this browser, without Nix: "+from))
}

func (p *browserProg) federation() (string, error) {
	if p.root == "" {
		root, err := spec.Find(p.dir)
		if err != nil {
			return "", err
		}
		p.root = root
	}
	return p.root, nil
}

// elsewhere is the answer for what needs Nix, keys or the machines: the
// command that does it, on a computer with Nix, from this federation.
func (p *browserProg) elsewhere(what, why string, then ...string) error {
	fmt.Fprintf(p.out, "%s %s.\n\n", p.u.Bold(what), why)
	fmt.Fprintln(p.out, "It runs on a computer with Nix, in this federation (download saves it as a .tar);")
	fmt.Fprintln(p.out, "the federation's flake brings clan and cclan with it:")
	for _, t := range then {
		p.u.Example(t, "")
	}
	return exitError{code: exitProblem}
}

// ---------------------------------------------------------------- clan

type clanInventory struct {
	Meta struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Domain      string `json:"domain"`
	} `json:"meta"`
	Inventory struct {
		Machines map[string]struct {
			Description string   `json:"description"`
			Tags        []string `json:"tags"`
			Deploy      struct {
				TargetHost string `json:"targetHost"`
			} `json:"deploy"`
		} `json:"machines"`
		Instances map[string]struct {
			Module struct {
				Name  string `json:"name"`
				Input string `json:"input"`
			} `json:"module"`
		} `json:"instances"`
	} `json:"inventory"`
}

func (p *browserProg) inventory() (*clanInventory, error) {
	root, err := p.federation()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, "cclan", "clan.json"))
	if err != nil {
		return nil, errors.New("cclan/clan.json is not generated yet, so clan has no inventory to read: run cclan gen --write")
	}
	var inv clanInventory
	if err := json.Unmarshal(data, &inv); err != nil {
		return nil, fmt.Errorf("cclan/clan.json: %v", err)
	}
	return &inv, nil
}

func (p *browserProg) machineNames(inv *clanInventory) []string {
	var names []string
	for n := range inv.Inventory.Machines {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func (p *browserProg) clan(args []string) error {
	words := positional(args)
	sub := strings.Join(first(words, 2), " ")
	switch {
	case len(args) == 0 || has(args, "--help", "-h") && len(words) == 0:
		return p.clanHelp()
	case has(args, "--version", "-V") && len(words) == 0:
		fmt.Fprintf(p.out, "clan in this browser: cclan %s reads what clan reads (cclan/clan.json); Nix is not here\n", Version)
		return nil
	case sub == "show" || len(words) == 1 && words[0] == "show":
		inv, err := p.inventory()
		if err != nil {
			return err
		}
		p.whence("meta of cclan/clan.json")
		fmt.Fprintf(p.out, "Name: %s\nDescription: %s\n", inv.Meta.Name, inv.Meta.Description)
		return nil
	case sub == "machines list":
		inv, err := p.inventory()
		if err != nil {
			return err
		}
		tags := flagValues(args, "--tags")
		p.whence("the inventory in cclan/clan.json")
		for _, n := range p.machineNames(inv) {
			if hasAll(inv.Inventory.Machines[n].Tags, tags) {
				fmt.Fprintln(p.out, n)
			}
		}
		return nil
	case sub == "vars check" || sub == "vars list":
		machine := ""
		if len(words) > 2 {
			machine = words[2]
		}
		return p.vars(machine, words[min(len(words), 3):], words[1] == "check")
	case sub == "vars generate":
		return p.elsewhere("clan vars generate", "asks for API keys and encrypts them with the operator's age key",
			"nix develop -c cclan up <city> --write   # clan vars asks there, once")
	case sub == "vars get" || sub == "vars set":
		return exitError{code: exitProblem, msg: "keys never come to the browser: clan vars keeps them encrypted on the operator's computer and the city's machine"}
	case sub == "machines update" || sub == "machines install":
		var then []string
		if len(words) > 2 {
			then = append(then, "nix develop -c cclan plan                   # what changes on "+words[2])
			for _, city := range p.citiesOn(words[2]) {
				then = append(then, "nix develop -c cclan up "+city+" --write")
			}
		}
		if len(then) < 2 {
			then = append(then, "nix develop -c cclan up <city> --write")
		}
		return p.elsewhere("clan "+sub, "builds NixOS with Nix and switches the machine over ssh; cclan up runs it, after clan vars", then...)
	case len(words) > 0 && (words[0] == "ssh" || words[0] == "backups" || words[0] == "flash"):
		return p.elsewhere("clan "+words[0], "reaches the machines themselves",
			"nix develop -c clan "+strings.Join(args, " "))
	}
	return exitError{code: exitUsage, msg: fmt.Sprintf("`clan %s` does not run in the browser; `clan --help` lists what does", strings.Join(args, " "))}
}

func (p *browserProg) clanHelp() error {
	u := p.u
	fmt.Fprintln(p.out, u.Bold("clan")+", in this browser")
	fmt.Fprintln(p.out)
	fmt.Fprintln(p.out, "clan builds and deploys with Nix, which does not run in a browser. What clan reads")
	fmt.Fprintln(p.out, "does: cclan compiles the federation into cclan/clan.json, the inventory clan.nix")
	fmt.Fprintln(p.out, "hands clan, and answers from it.")
	fmt.Fprintln(p.out)
	for _, l := range [][2]string{
		{"clan show", "the clan's name and description"},
		{"clan machines list [--tags t...]", "the machines, as clan lists them"},
		{"clan vars check <machine>", "which keys clan vars has, and which it will ask for"},
		{"clan vars list <machine>", "the vars cclan declares for a machine (names, never values)"},
		{"nix flake metadata", "the flake's inputs, locked or not"},
	} {
		fmt.Fprintf(p.out, "  %-36s %s\n", u.Cmd(l[0]), u.Dim(l[1]))
	}
	fmt.Fprintln(p.out)
	fmt.Fprintln(p.out, "machines update, machines install and vars generate run on a computer with Nix;")
	fmt.Fprintln(p.out, "here they say how. "+u.Cmd("cclan up <city>")+" shows the exact clan steps of a deploy.")
	return nil
}

// citiesOn names the active cities a machine runs.
func (p *browserProg) citiesOn(machine string) []string {
	root, err := p.federation()
	if err != nil {
		return nil
	}
	repo, err := spec.Load(root)
	if err != nil {
		return nil
	}
	var out []string
	for _, city := range repo.Active() {
		if city.Node != nil && city.Node.Host() != nil && city.Node.Host().ID == machine {
			out = append(out, city.Name)
		}
	}
	sort.Strings(out)
	return out
}

// varsOf lists the generators cclan declares on a machine: one per city with
// host services, holding the names of its API keys.
type varGen struct {
	City, Name string
	Keys       []string
}

func (p *browserProg) vars(machine string, rest []string, check bool) error {
	if machine == "" {
		return exitError{code: exitUsage, msg: "which machine? clan vars check <machine>"}
	}
	inv, err := p.inventory()
	if err != nil {
		return err
	}
	if _, ok := inv.Inventory.Machines[machine]; !ok {
		return fmt.Errorf("no machine %s; clan machines list: %s", machine, strings.Join(p.machineNames(inv), ", "))
	}
	repo, err := spec.Load(p.root)
	if err != nil {
		return err
	}
	var gens []varGen
	for _, city := range repo.Active() {
		if city.Node == nil || city.Node.Host() == nil || city.Node.Host().ID != machine {
			continue
		}
		if keys := spec.ServiceKeys(city.Services); len(keys) > 0 {
			gens = append(gens, varGen{City: city.Name, Name: "pol-" + city.Name + "-keys", Keys: keys})
		}
	}
	sort.Slice(gens, func(i, j int) bool { return gens[i].Name < gens[j].Name })
	u := p.u
	p.whence("the cities on " + machine + " and the names under vars/")
	if len(gens) == 0 {
		fmt.Fprintf(p.out, "%s: no city on it asks clan vars for keys\n", machine)
	}
	missing := 0
	for _, g := range gens {
		_, err := os.Stat(filepath.Join(p.root, "vars", "per-machine", machine, g.Name))
		have := err == nil
		if !have {
			missing++
		}
		if len(rest) > 0 && rest[0] != g.Name {
			continue
		}
		state := u.Paint(ui.Green, "in clan vars")
		if !have {
			state = u.Paint(ui.Orange, "missing") + u.Dim(", asked on `cclan up "+g.City+" --write`")
		}
		fmt.Fprintf(p.out, "%s  %s\n", u.Bold(g.Name), state)
		for _, k := range g.Keys {
			fmt.Fprintf(p.out, "    %-24s %s\n", k, u.Dim("secret: encrypted for "+machine+", never here"))
		}
	}
	fmt.Fprintln(p.out, u.Dim("clan-core's own vars (host keys and the like) are generated on the operator's computer and checked there"))
	if check && missing > 0 {
		return exitError{code: exitProblem}
	}
	return nil
}

// ---------------------------------------------------------------- nix

type flakeLock struct {
	Nodes map[string]struct {
		Inputs   map[string]json.RawMessage `json:"inputs"`
		Locked   map[string]any             `json:"locked"`
		Original map[string]any             `json:"original"`
	} `json:"nodes"`
	Root string `json:"root"`
}

var (
	flakeDescription = regexp.MustCompile(`(?m)^\s*description\s*=\s*"([^"]*)"`)
	flakeInputURL    = regexp.MustCompile(`(?m)^\s*(?:inputs\.)?([A-Za-z][\w-]*)\.url\s*=\s*"([^"]*)"`)
)

func (p *browserProg) nix(args []string) error {
	words := positional(args)
	switch {
	case len(args) == 0 || has(args, "--version") && len(words) == 0:
		fmt.Fprintln(p.out, "nix is not in this browser: it builds on a computer with Nix. Here cclan reads")
		fmt.Fprintln(p.out, "the flake: "+p.u.Cmd("nix flake metadata")+" lists its inputs from flake.lock.")
		if len(args) == 0 {
			return exitError{code: exitUsage}
		}
		return nil
	case strings.Join(first(words, 2), " ") == "flake metadata" || strings.Join(first(words, 2), " ") == "flake info":
		return p.flakeMetadata()
	case len(words) > 0 && (words[0] == "build" || words[0] == "run" || words[0] == "develop" || words[0] == "eval" || words[0] == "shell" || words[0] == "flake"):
		return p.elsewhere("nix "+strings.Join(first(words, 2), " "), "evaluates and builds with Nix",
			"nix "+strings.Join(args, " "))
	}
	return exitError{code: exitUsage, msg: fmt.Sprintf("`nix %s` does not run in the browser; `nix flake metadata` does", strings.Join(args, " "))}
}

func (p *browserProg) flakeMetadata() error {
	root, err := p.federation()
	if err != nil {
		return err
	}
	u := p.u
	src, err := os.ReadFile(filepath.Join(root, "flake.nix"))
	if err != nil {
		return errors.New("this federation has no flake.nix; cclan init writes one, with clan-core, cclan and pol as inputs")
	}
	p.whence("flake.nix and flake.lock")
	fmt.Fprintf(p.out, "%s %s\n", u.Bold("Resolved URL:"), "path:"+root)
	if m := flakeDescription.FindSubmatch(src); m != nil {
		fmt.Fprintf(p.out, "%s  %s\n", u.Bold("Description:"), m[1])
	}
	data, err := os.ReadFile(filepath.Join(root, "flake.lock"))
	if err != nil {
		fmt.Fprintf(p.out, "%s       %s\n", u.Bold("Inputs:"), u.Paint(ui.Orange, "not locked yet")+u.Dim(": nix flake lock pins them on the operator's computer"))
		inputs := flakeInputURL.FindAllSubmatch(src, -1)
		for i, m := range inputs {
			branch := "├───"
			if i == len(inputs)-1 {
				branch = "└───"
			}
			fmt.Fprintf(p.out, "%s%s: %s\n", branch, u.Bold(string(m[1])), m[2])
		}
		return nil
	}
	var lock flakeLock
	if err := json.Unmarshal(data, &lock); err != nil {
		return fmt.Errorf("flake.lock: %v", err)
	}
	fmt.Fprintln(p.out, u.Bold("Inputs:"))
	p.lockTree(&lock, lock.Root, "", 0)
	return nil
}

func (p *browserProg) lockTree(lock *flakeLock, node, indent string, depth int) {
	n, ok := lock.Nodes[node]
	if !ok || depth > 8 {
		return
	}
	var names []string
	for k := range n.Inputs {
		names = append(names, k)
	}
	sort.Strings(names)
	for i, name := range names {
		last := i == len(names)-1
		branch, next := "├───", "│   "
		if last {
			branch, next = "└───", "    "
		}
		var target string
		var follows []string
		if json.Unmarshal(n.Inputs[name], &target) != nil {
			_ = json.Unmarshal(n.Inputs[name], &follows)
			fmt.Fprintf(p.out, "%s%s%s follows input '%s'\n", indent, branch, p.u.Bold(name), strings.Join(follows, "/"))
			continue
		}
		fmt.Fprintf(p.out, "%s%s%s: %s\n", indent, branch, p.u.Bold(name), lockedRef(lock.Nodes[target].Locked))
		p.lockTree(lock, target, indent+next, depth+1)
	}
}

// lockedRef writes a locked input the way nix names it, with its date.
func lockedRef(l map[string]any) string {
	s := func(k string) string { v, _ := l[k].(string); return v }
	var ref string
	switch s("type") {
	case "github", "gitlab", "sourcehut":
		ref = s("type") + ":" + s("owner") + "/" + s("repo") + "/" + s("rev")
	case "git":
		ref = "git+" + s("url") + "?rev=" + s("rev")
	case "path":
		ref = "path:" + s("path")
	default:
		ref = s("url")
		if ref == "" {
			ref = s("type")
		}
	}
	if t, ok := l["lastModified"].(float64); ok && t > 0 {
		ref += " (" + time.Unix(int64(t), 0).UTC().Format("2006-01-02") + ")"
	}
	return ref
}

// ---------------------------------------------------------------- words

// positional drops flags (and the values of the flags that take one).
func positional(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			if a == "--tags" || a == "--flake" {
				for i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") && a == "--tags" {
					i++
				}
				if a == "--flake" {
					i++
				}
			}
			continue
		}
		out = append(out, a)
	}
	return out
}

func flagValues(args []string, name string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		if args[i] == name {
			for i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				out = append(out, args[i])
			}
		}
	}
	return out
}

func first(s []string, n int) []string {
	if len(s) < n {
		return s
	}
	return s[:n]
}

func has(args []string, names ...string) bool {
	for _, a := range args {
		for _, n := range names {
			if a == n {
				return true
			}
		}
	}
	return false
}

func hasAll(tags, want []string) bool {
	for _, w := range want {
		if !has(tags, w) {
			return false
		}
	}
	return true
}
