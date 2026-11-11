package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/zuchiangmai/cclan/internal/clan"
	"github.com/zuchiangmai/cclan/internal/compile"
	"github.com/zuchiangmai/cclan/internal/diff"
	"github.com/zuchiangmai/cclan/internal/spec"
	"github.com/zuchiangmai/cclan/internal/ui"
)

var checkCmd = &command{
	name:    "check",
	summary: "Validates cclan.toml and cities/*.toml, and that cclan/ is up to date",
	about:   "Exits non-zero on any problem, so it fits a CI job on every pull request.",
	run: func(c *Ctx, _ *flag.FlagSet, _ []string) error {
		root, err := c.Root()
		if err != nil {
			return err
		}
		u := c.UI
		repo, err := spec.Load(root)
		var ps spec.Problems
		if errors.As(err, &ps) {
			if c.JSON {
				_ = u.JSON(ps)
				return exitError{code: 1}
			}
			var rows [][]string
			for _, p := range ps {
				where := p.File
				if p.Line > 0 {
					where = fmt.Sprintf("%s:%d", p.File, p.Line)
				}
				rows = append(rows, []string{where, p.Msg})
			}
			u.Table([]string{"Where", "Problem"}, rows)
			return exitError{code: 1, msg: plural(len(ps), "problem", "problems") + " found"}
		}
		if err != nil {
			return err
		}
		a, states, err := compiled(root, repo)
		if err != nil {
			return err
		}
		var stale []string
		for _, s := range states {
			if s.Status != "same" {
				stale = append(stale, s.Path)
			}
		}
		machines := len(a.Clan["inventory"].(map[string]any)["machines"].(map[string]any))
		var sunset []string
		for _, city := range repo.Cities {
			if city.Phase(c.Now) == spec.PhaseSunset {
				sunset = append(sunset, city.Name)
			}
		}
		warnings := repo.Warnings()
		if c.JSON {
			notes := []string{}
			for _, w := range warnings {
				notes = append(notes, w.String())
			}
			return u.JSON(map[string]any{
				"ok": len(stale) == 0, "cities": len(repo.Cities), "machines": machines,
				"instances": len(a.Instances), "stale": stale, "sunset": sunset, "pending": a.Pending,
				"warnings": notes,
			})
		}
		status := "ok"
		if len(stale) > 0 {
			status = "stale"
		}
		u.Printf("%s  %s: %s, %s, %s, %s\n", u.Status(status), repo.Federation.Name,
			plural(len(repo.Cities), "city", "cities"), plural(len(repo.Nodes()), "node", "nodes"), plural(machines, "machine", "machines"),
			plural(len(a.Instances), "clan instance", "clan instances"))
		for _, name := range a.Pending {
			u.Warn("(%s) has no log keys yet: `cclan up` generates them, then the other nodes cosign it", name)
		}
		for _, name := range sunset {
			city := repo.City(name)
			u.Warn("(%s) %s, run `cclan sunset %s --write` to back it up and archive it", name, city.WindowNote(c.Now), name)
		}
		for _, w := range warnings {
			u.Warn("%s", w.String())
		}
		if len(stale) > 0 {
			return exitError{code: 1, msg: strings.Join(stale, ", ") + " out of date, run `cclan gen --write`"}
		}
		return nil
	},
}

var genCmd = &command{
	name:    "gen",
	summary: "Writes cclan/clan.json, cclan/registry.json and cclan/dns.txt",
	about: "The generated files are committed with the specs: clan reads cclan/clan.json\n" +
		"through clan.nix, the portal publishes the registry, and dns.txt lists the records\n" +
		"every public name needs. Each node's log keys come from clan vars, so after a new\n" +
		"node's first `clan vars generate` another gen hands them to every other node.",
	write: true,
	run: func(c *Ctx, _ *flag.FlagSet, _ []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		_, states, err := compiled(repo.Root, repo)
		if err != nil {
			return err
		}
		if c.Write {
			if err := writeStates(repo.Root, states); err != nil {
				return err
			}
		}
		if c.JSON {
			return c.UI.JSON(states)
		}
		var rows [][]string
		for _, s := range states {
			status := s.Status
			if c.Write && status != "same" {
				status = "written"
			}
			rows = append(rows, []string{s.Path, c.UI.Status(status)})
		}
		c.UI.Table([]string{"File", "Status"}, rows)
		if !c.Write && anyChanged(states) {
			c.UI.Notice()
		}
		return nil
	},
}

var planCmd = &command{
	name:    "plan",
	args:    "[city...]",
	summary: "Shows what would change in the clan inventory, and what clan would run",
	about: "Compares the specs with cclan/clan.json on disk, or with the version in a git\n" +
		"revision (--against main), and lists machines, instances and secret scopes that\n" +
		"change. `commons` selects the federation's own machines.",
	example: []string{
		"cclan plan",
		"cclan plan lanna --diff",
		"cclan plan --against origin/main",
	},
	flags: func(fs *flag.FlagSet) {
		fs.Bool("diff", false, "also print a line diff of every changed file")
		fs.String("against", "", "compare with the generated files of a git revision")
	},
	run: runPlan,
}

type change struct {
	Op       string   `json:"op"` // + - ~
	Kind     string   `json:"kind"`
	Name     string   `json:"name"`
	Owner    string   `json:"owner"`
	Detail   string   `json:"detail,omitempty"`
	Machines []string `json:"machines,omitempty"`
}

func runPlan(c *Ctx, fs *flag.FlagSet, args []string) error {
	repo, err := c.Repo()
	if err != nil {
		return err
	}
	sel, err := selectOwners(repo, args)
	if err != nil {
		return err
	}
	a, states, err := compiled(repo.Root, repo)
	if err != nil {
		return err
	}
	disk := append([]fileState{}, states...)
	if rev := fs.Lookup("against").Value.String(); rev != "" {
		for i := range states {
			old, err := c.Runner.Output(c.Context, clan.Cmd{Name: "git", Args: []string{"-C", repo.Root, "show", rev + ":" + states[i].Path}})
			states[i].Old = old
			switch {
			case err != nil:
				states[i].Status = "new"
				states[i].Old = nil
			case string(old) == string(states[i].New):
				states[i].Status = "same"
			default:
				states[i].Status = "changed"
			}
		}
	}

	var oldClan []byte
	for _, s := range states {
		if s.Path == compile.ClanFile {
			oldClan = s.Old
		}
	}
	newClan, _ := json.Marshal(a.Clan)
	changes, affected, removed := planChanges(oldClan, newClan, a.Instances, repo)

	only := map[string]bool{}
	if len(args) > 0 {
		only = sel.labels()
		var kept []change
		for _, ch := range changes {
			if only[ch.Owner] || len(filterMachines(repo, ch.Machines, only)) > 0 {
				kept = append(kept, ch)
			}
		}
		changes = kept
		affected = filterMachines(repo, affected, only)
		removed = filterMachines(repo, removed, only)
	}

	if c.JSON {
		return c.UI.JSON(map[string]any{"changes": changes, "deploy": affected, "removed": removed, "files": states})
	}
	u := c.UI
	if len(changes) == 0 && !anyChanged(states) {
		u.Println("nothing to plan: cclan/ matches the specs")
		u.Println(u.Dim("clan machines update is idempotent; `cclan up` redeploys anyway"))
		return nil
	}
	var rows [][]string
	for _, ch := range changes {
		op := ch.Op
		switch op {
		case "+":
			op = u.Paint(ui.Green, op)
		case "-":
			op = u.Paint(ui.Red, op)
		default:
			op = u.Paint(ui.Orange, op)
		}
		rows = append(rows, []string{op, ch.Kind, ch.Name, ch.Owner, ch.Detail})
	}
	if len(rows) > 0 {
		u.Table([]string{"Change", "Kind", "Name", "Owner", "Detail"}, rows)
		u.Println()
	}
	var files []string
	for _, s := range states {
		if s.Status != "same" {
			files = append(files, s.Path+" "+u.Status(s.Status))
		}
	}
	if len(files) > 0 {
		u.Println("files: " + strings.Join(files, ", "))
	}
	if fs.Lookup("diff").Value.String() == "true" {
		for _, s := range states {
			if s.Status == "same" {
				continue
			}
			u.Println()
			u.Println(u.Bold("--- " + s.Path))
			u.Printf("%s", diff.Unified(diff.Lines(string(s.Old), string(s.New)), 3, func(k byte, l string) string {
				switch k {
				case '+':
					return u.Paint(ui.Green, l)
				case '-':
					return u.Paint(ui.Red, l)
				case '@':
					return u.Paint(ui.Fuschia, l)
				}
				return l
			}))
		}
	}
	if len(removed) > 0 {
		u.Println()
		u.Printf("leaving the inventory: %s (decommission at the provider once backed up)\n", strings.Join(removed, ", "))
	}
	deploy := sel
	if len(args) == 0 {
		deploy = selection{}
		for _, id := range affected {
			if o, _ := repo.Machine(id); o != nil {
				if o.Kind == spec.KindCommons {
					deploy.commons = true
				} else if city := repo.City(o.Name); city != nil && !containsCity(deploy.cities, city) {
					deploy.cities = append(deploy.cities, city)
				}
			}
		}
	}
	steps, notes, err := deploySteps(repo, deploy, disk, false)
	if err != nil {
		return err
	}
	u.Println()
	for _, n := range notes {
		u.Println(n)
	}
	if len(steps) > 0 {
		u.Println("then `cclan up" + strings.TrimRight(" "+strings.Join(args, " "), " ") + " --write` runs:")
		for _, s := range steps {
			u.Example(s.text, "")
		}
	}
	return nil
}

func containsCity(list []*spec.City, c *spec.City) bool {
	for _, x := range list {
		if x == c {
			return true
		}
	}
	return false
}

// planChanges diffs two compiled clan.json documents structurally.
func planChanges(oldJSON, newJSON []byte, owners map[string]string, repo *spec.Repo) ([]change, []string, []string) {
	var oldDoc, newDoc map[string]any
	_ = json.Unmarshal(oldJSON, &oldDoc)
	_ = json.Unmarshal(newJSON, &newDoc)
	get := func(doc map[string]any, path ...string) map[string]any { return obj(doc, path...) }
	ownerOfMachine := func(id string) string {
		if o, _ := repo.Machine(id); o != nil {
			return o.Label()
		}
		if i := strings.Index(id, "-"); i > 0 {
			return id[:i]
		}
		return id
	}
	ownerOfInstance := func(name string) string {
		if o, ok := owners[name]; ok {
			if o == repo.Federation.Name {
				return "commons"
			}
			return o
		}
		if strings.HasPrefix(name, "cclan-") {
			return "commons"
		}
		if i := strings.Index(name, "-"); i > 0 {
			return name[:i]
		}
		return name
	}

	var changes []change
	affected := map[string]bool{}
	var removed []string

	oldM, newM := get(oldDoc, "inventory", "machines"), get(newDoc, "inventory", "machines")
	for _, id := range keys(newM) {
		if _, ok := oldM[id]; !ok {
			changes = append(changes, change{"+", "machine", id, ownerOfMachine(id), "", nil})
			affected[id] = true
		} else if !reflect.DeepEqual(oldM[id], newM[id]) {
			changes = append(changes, change{"~", "machine", id, ownerOfMachine(id), "tags or deploy target", nil})
			affected[id] = true
		}
	}
	for _, id := range keys(oldM) {
		if _, ok := newM[id]; !ok {
			changes = append(changes, change{"-", "machine", id, ownerOfMachine(id), "", nil})
			removed = append(removed, id)
		}
	}

	oldI, newI := get(oldDoc, "inventory", "instances"), get(newDoc, "inventory", "instances")
	for _, name := range keys(newI) {
		inst, _ := newI[name].(map[string]any)
		before, existed := oldI[name].(map[string]any)
		if existed && reflect.DeepEqual(before, inst) {
			continue
		}
		module, _ := get(inst, "module")["name"].(string)
		ms := members(newDoc, inst)
		op := "~"
		if !existed {
			op = "+"
		}
		changes = append(changes, change{op, "instance", name, ownerOfInstance(name), module, ms})
		for _, m := range impacted(module, oldDoc, newDoc, before, inst) {
			affected[m] = true
		}
	}
	for _, name := range keys(oldI) {
		if _, ok := newI[name]; ok {
			continue
		}
		inst, _ := oldI[name].(map[string]any)
		module, _ := get(inst, "module")["name"].(string)
		changes = append(changes, change{"-", "instance", name, ownerOfInstance(name), module, members(oldDoc, inst)})
		for _, m := range impacted(module, oldDoc, newDoc, inst, nil) {
			affected[m] = true
		}
	}

	oldR, newR := get(oldDoc, "vars", "settings", "recipients", "hosts"), get(newDoc, "vars", "settings", "recipients", "hosts")
	defaultChanged := !reflect.DeepEqual(get(oldDoc, "vars", "settings", "recipients")["default"], get(newDoc, "vars", "settings", "recipients")["default"])
	for _, id := range keys(newM) {
		if reflect.DeepEqual(oldR[id], newR[id]) && (newR[id] != nil || !defaultChanged) {
			continue
		}
		if _, existed := oldM[id]; !existed {
			continue // a new machine is already listed above
		}
		changes = append(changes, change{"~", "secrets", id, ownerOfMachine(id), "who can decrypt (stewards, operators)", nil})
		affected[id] = true
	}
	if !reflect.DeepEqual(get(oldDoc, "meta"), get(newDoc, "meta")) && len(oldDoc) > 0 {
		changes = append(changes, change{"~", "meta", "clan", "commons", "name, domain or description", nil})
	}
	return changes, keys(affected), removed
}

// filterMachines keeps the machines of the selected owners, the nodes the
// selected cities live on and the portal, whose registry lists them.
func filterMachines(repo *spec.Repo, ids []string, only map[string]bool) []string {
	serves := map[string]bool{}
	for _, c := range repo.Cities {
		if !only[c.Name] {
			continue
		}
		if c.Node != nil && c.Node.Host() != nil {
			serves[c.Node.Host().ID] = true
		}
		if m := portalMachine(repo); m != nil {
			serves[m.ID] = true
		}
	}
	var out []string
	for _, id := range ids {
		if o, _ := repo.Machine(id); (o != nil && only[o.Label()]) || serves[id] {
			out = append(out, id)
		}
	}
	return out
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// obj walks a decoded JSON document.
func obj(v any, path ...string) map[string]any {
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return map[string]any{}
		}
		v = m[p]
	}
	m, _ := v.(map[string]any)
	if m == nil {
		return map[string]any{}
	}
	return m
}

// machineTags returns the tags of a machine in a compiled document.
func machineTags(doc map[string]any, id string) map[string]bool {
	out := map[string]bool{}
	tags, _ := obj(doc, "inventory", "machines", id)["tags"].([]any)
	for _, t := range tags {
		if s, ok := t.(string); ok {
			out[s] = true
		}
	}
	return out
}

// members lists the machines an instance reaches, explicitly or by tag.
func members(doc, inst map[string]any) []string {
	set := map[string]bool{}
	for _, r := range obj(inst, "roles") {
		for m := range obj(r, "machines") {
			set[m] = true
		}
		for tag := range obj(r, "tags") {
			for id := range obj(doc, "inventory", "machines") {
				if machineTags(doc, id)[tag] {
					set[id] = true
				}
			}
		}
	}
	return keys(set)
}

// view is what one machine sees of an instance: its roles with the role,
// tag and machine settings that apply to it.
func view(doc, inst map[string]any, id string) map[string]any {
	if inst == nil {
		return nil
	}
	tags := machineTags(doc, id)
	roles := map[string]any{}
	for name, r := range obj(inst, "roles") {
		role, _ := r.(map[string]any)
		mine, in := obj(role, "machines")[id]
		applied := map[string]any{}
		for tag, v := range obj(role, "tags") {
			if tags[tag] {
				applied[tag] = v
				in = true
			}
		}
		if !in {
			continue
		}
		roles[name] = map[string]any{"settings": role["settings"], "machine": mine, "tags": applied}
	}
	return map[string]any{"module": inst["module"], "roles": roles}
}

// impacted returns the machines that must be redeployed when an instance
// changes. Services whose members configure each other (a mesh, and any
// module cclan does not know) redeploy every member. For the rest a machine
// is affected when its own view changes, and a backup or monitoring server
// is affected whenever its set of clients changes.
func impacted(module string, oldDoc, newDoc, before, after map[string]any) []string {
	all := map[string]bool{}
	for _, m := range members(oldDoc, before) {
		all[m] = true
	}
	for _, m := range members(newDoc, after) {
		all[m] = true
	}
	alive := func(id string) bool { _, ok := obj(newDoc, "inventory", "machines")[id]; return ok }
	var out []string
	switch {
	case localModules[module]:
		for _, m := range keys(all) {
			if alive(m) && !reflect.DeepEqual(view(oldDoc, before, m), view(newDoc, after, m)) {
				out = append(out, m)
			}
		}
	case serverModules[module]:
		changed := false
		for _, m := range keys(all) {
			if !reflect.DeepEqual(view(oldDoc, before, m), view(newDoc, after, m)) {
				changed = true
				if alive(m) {
					out = append(out, m)
				}
			}
		}
		if changed {
			for m := range obj(after, "roles", "server", "machines") {
				out = append(out, m)
			}
		}
	default:
		for _, m := range keys(all) {
			if alive(m) {
				out = append(out, m)
			}
		}
	}
	return out
}

// localModules only ever read the machine's own settings.
var localModules = map[string]bool{
	"@cclan/base": true, "@cclan/sibian": true, "@cclan/portal": true, "@cclan/app": true,
	"users": true, "internet": true, "p2p-ssh-iroh": true, "sshd": true,
}

// serverModules have a server that knows every client.
var serverModules = map[string]bool{"borgbackup": true, "monitoring": true}
