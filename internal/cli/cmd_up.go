package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zuchiangmai/cclan/internal/clan"
	"github.com/zuchiangmai/cclan/internal/spec"
)

var upCmd = &command{
	name:    "up",
	args:    "[city...]",
	summary: "Generates, then lets clan create secrets and deploy",
	about: "In order: `cclan gen`; with --install, for machines clan has not installed yet:\n" +
		"init-hardware-config, a disk layout and `clan machines install`; then\n" +
		"`clan vars generate` (it asks once for each new city's API keys) and\n" +
		"`clan machines update` for the rest. A city deploys the node it lives on and the\n" +
		"portal, whose registry shows its stage. Every step is printed before it runs.\n" +
		"`commons` selects the federation's own machines.",
	example: []string{
		"cclan up tokyo --write",
		"cclan up lanna --install --write # => https://lanna.zuzalu.ink",
		"cclan up commons --write",
	},
	write: true,
	flags: func(fs *flag.FlagSet) {
		fs.Bool("install", false, "install machines clan has not installed yet (wipes their disks)")
		fs.Bool("force", false, "deploy closed pop-up cities, or from a repo behind its upstream")
	},
	run: runUp,
}

type step struct {
	cmd   clan.Cmd
	gen   bool // cclan's own `gen --write`
	regen bool // compile again first: vars may have changed since the plan
	note  bool // printed, not run
	text  string
	why   string
}

func runUp(c *Ctx, fs *flag.FlagSet, args []string) error {
	repo, err := c.Repo()
	if err != nil {
		return err
	}
	sel, err := selectOwners(repo, args)
	if err != nil {
		return err
	}
	install := fs.Lookup("install").Value.String() == "true"
	force := fs.Lookup("force").Value.String() == "true"
	explicit := map[string]bool{}
	for _, a := range args {
		explicit[a] = true
	}
	u := c.UI

	// Lifecycle: archived and closed cities are not deployed.
	var notes []string
	if !force {
		if behind := behindUpstream(c, repo.Root); behind > 0 {
			return fmt.Errorf("the repo is %d commit(s) behind its upstream: someone deployed after you; git pull first, or pass --force", behind)
		}
	}
	var cities []*spec.City
	for _, city := range sel.cities {
		switch city.Phase(c.Now) {
		case spec.PhaseArchived:
			if explicit[city.Name] {
				notes = append(notes, fmt.Sprintf("(%s) is archived, nothing to deploy", city.Name))
			}
			continue
		case spec.PhaseDraft:
			if explicit[city.Name] {
				notes = append(notes, fmt.Sprintf("(%s) has no node to run on yet, see `cclan city show %s`", city.Name, city.Name))
			}
			continue
		case spec.PhaseSunset:
			if !force {
				msg := fmt.Sprintf("(%s) %s; run `cclan sunset %s --write`, or pass --force", city.Name, city.WindowNote(c.Now), city.Name)
				if explicit[city.Name] {
					return fmt.Errorf("%s", msg)
				}
				notes = append(notes, msg)
				continue
			}
		}
		cities = append(cities, city)
	}
	sel.cities = cities

	_, states, err := compiled(repo.Root, repo)
	if err != nil {
		return err
	}
	steps, more, err := deploySteps(repo, sel, states, install)
	if err != nil {
		return err
	}
	notes = append(notes, more...)

	page := "up"
	if len(args) > 0 {
		page += " " + strings.Join(args, " ")
	}
	u.Header(page)
	u.Println()
	for _, n := range notes {
		u.Println(n)
	}
	if len(notes) > 0 {
		u.Println()
	}
	var planned []map[string]string
	for _, s := range steps {
		planned = append(planned, map[string]string{"run": s.text, "why": s.why})
	}
	c.Result("steps", planned)
	c.Result("notes", notes)
	prompts := pendingPrompts(repo, selectedMachines(repo, sel), steps)
	c.Result("prompts", prompts)
	if len(steps) == 0 {
		u.Println("nothing to run")
		return nil
	}
	var rows [][]string
	for i, s := range steps {
		rows = append(rows, []string{fmt.Sprint(i + 1), u.Cmd(s.text), s.why})
	}
	u.Table([]string{"#", "Run", "Why"}, rows)
	if len(prompts) > 0 {
		u.Println()
		u.Println("clan vars will ask for these API keys, hidden, once; empty keeps a service off:")
		var rows [][]string
		for _, p := range prompts {
			rows = append(rows, []string{p.City, p.Key, p.Generator, p.Machine})
		}
		u.Table([]string{"City", "Key", "Generator", "Machine"}, rows)
	}
	if !c.Write {
		u.Notice()
		return nil
	}
	if c.NoInput && len(prompts) > 0 {
		return exitError{code: exitPerson, msg: "--no-input: clan vars would ask a person for " + plural(len(prompts), "API key", "API keys") +
			"; run the same `cclan up --write` on a terminal once, later runs do not ask again"}
	}

	if err := offlineSteps(c, steps); err != nil {
		return err
	}
	var env []string
	if repo.Federation.Secrets.Store == "age" {
		var key string
		env, key = clan.AgeIdentityEnv(c.Home)
		if key != "" {
			u.Println()
			u.Println(u.Dim("no age identity found, using " + key + " (AGE_KEYFILE) to decrypt"))
		}
	}
	for i, s := range steps {
		u.Println()
		u.Printf("%s %s\n", u.Dim(fmt.Sprintf("[%d/%d]", i+1, len(steps))), u.Cmd(s.text))
		if s.gen {
			if s.regen {
				if _, states, err = compiled(repo.Root, repo); err != nil {
					return err
				}
			}
			if err := writeStates(repo.Root, states); err != nil {
				return err
			}
			for _, st := range states {
				if st.Status != "same" {
					u.Printf("(%s) written\n", st.Path)
				}
			}
			continue
		}
		cmd := s.cmd
		cmd.Env = append(cmd.Env, env...)
		if err := c.Runner.Run(c.Context, cmd); err != nil {
			return fmt.Errorf("step %d failed: %w\nfix it and run the same `cclan up` again; finished steps are skipped or harmless to repeat", i+1, err)
		}
	}
	u.Println()
	var urls []string
	for _, o := range sel.owners(repo) {
		for _, e := range endpointsOf(repo, o) {
			u.Println(u.Dim("# => ") + e)
			urls = append(urls, e)
		}
	}
	c.Result("endpoints", urls)
	for _, city := range sel.cities {
		if steps := nextSteps(city, city.Stage(installedIn(repo.Root))); len(steps) > 0 && !city.Founded() {
			u.Println()
			u.Printf("(%s) next:\n", city.Name)
			for _, s := range steps {
				u.Println("  " + s)
			}
		}
	}
	return nil
}

// pendingPrompts lists the API keys `clan vars generate` (or `clan machines
// install`) will ask for: the keys of every city on these machines whose
// generator has no vars in the repository yet. Only the names: cclan never
// sees a key, clan asks for it and encrypts it.
type prompt struct {
	Machine   string `json:"machine"`
	City      string `json:"city"`
	Generator string `json:"generator"`
	Key       string `json:"key"`
}

func pendingPrompts(repo *spec.Repo, machines []*spec.Machine, steps []step) []prompt {
	asks := false
	for _, s := range steps {
		if s.cmd.Name != "" && len(s.cmd.Args) >= 2 && (s.cmd.Args[0] == "vars" && s.cmd.Args[1] == "generate" || s.cmd.Args[0] == "machines" && s.cmd.Args[1] == "install") {
			asks = true
		}
	}
	if !asks {
		return nil
	}
	on := map[string]bool{}
	for _, m := range machines {
		on[m.ID] = true
	}
	var out []prompt
	for _, city := range repo.Active() {
		if city.Node == nil || city.Node.Host() == nil || !on[city.Node.Host().ID] {
			continue
		}
		id := city.Node.Host().ID
		gen := "pol-" + city.Name + "-keys"
		if _, err := os.Stat(filepath.Join(repo.Root, "vars", "per-machine", id, gen)); err == nil {
			continue
		}
		for _, k := range spec.ServiceKeys(city.Services) {
			out = append(out, prompt{Machine: id, City: city.Name, Generator: gen, Key: k})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		return a.Machine+" "+a.Generator+" "+a.Key < b.Machine+" "+b.Generator+" "+b.Key
	})
	return out
}

func cmdStep(c clan.Cmd) step { return step{cmd: c, text: c.String(), why: c.Why} }

// deploySteps is the ordered work `cclan up` does for a selection: regenerate
// cclan/ if stale, install machines clan has never installed (when install
// is set), then generate vars and update every installed machine.
func deploySteps(repo *spec.Repo, sel selection, states []fileState, install bool) ([]step, []string, error) {
	var steps []step
	var notes []string
	if anyChanged(states) {
		var changed []string
		for _, s := range states {
			if s.Status != "same" {
				changed = append(changed, s.Path)
			}
		}
		steps = append(steps, step{gen: true, text: "cclan gen --write", why: strings.Join(changed, ", ") + " out of date"})
	}
	var update []string
	machines := selectedMachines(repo, sel)
	if p := registryMachine(repo, sel, machines); p != nil {
		// zuzalu.ink reads every city's stage from the registry the portal
		// publishes: deploying a city without its portal leaves the order's
		// progress page behind. The portal is updated, never installed here.
		if installed(repo.Root, p.ID) || hasHardware(repo.Root, p.ID) {
			notes = append(notes, fmt.Sprintf("(%s) is updated too: its portal publishes the registry with each city's stage", p.ID))
			update = append(update, p.ID)
		} else {
			notes = append(notes, fmt.Sprintf("(%s) publishes the registry but is not installed yet: cclan up commons --install --write", p.ID))
		}
	}
	var fresh []string
	for _, m := range machines {
		switch {
		case installed(repo.Root, m.ID):
			update = append(update, m.ID)
		case install && m.Host == "":
			notes = append(notes, fmt.Sprintf("(%s) has no public host: boot the NixOS installer on it, then run `clan machines install %s --target-host root@<installer-ip>`", m.ID, m.ID))
		case install:
			t := m.Target()
			if !hasHardware(repo.Root, m.ID) {
				steps = append(steps, cmdStep(clan.InitHardware(m.ID, t)))
			}
			if !hasDisk(repo.Root, m.ID) {
				if m.Disk == "" {
					o, _ := repo.Machine(m.ID)
					return nil, nil, fmt.Errorf("(%s) needs a disk to install onto: set machines.%s.disk in %s", m.ID, m.Name, o.File)
				}
				steps = append(steps, cmdStep(clan.ApplyDisk(m.ID, m.Disk)))
			}
			steps = append(steps, cmdStep(clan.Install(m.ID, t)))
			fresh = append(fresh, m.ID)
		case hasHardware(repo.Root, m.ID):
			update = append(update, m.ID)
		default:
			notes = append(notes, fmt.Sprintf("(%s) is not installed yet, add --install to install it (wipes its disk)", m.ID))
		}
	}
	sort.Strings(update)
	if len(update) > 0 {
		// vars generate asks once for every new city's API keys (clan vars
		// prompts, empty allowed) before any machine switches.
		steps = append(steps, cmdStep(clan.VarsGenerate(update)), cmdStep(clan.Update(update)))
	}
	if len(fresh) > 0 {
		// `clan machines install` generates the machine's vars (its cities'
		// API keys) and records installedAt, which moves its cities to
		// `ready`; compile again so the registry shows the new stages.
		if len(update) == 0 {
			steps = append(steps, step{gen: true, regen: true, text: "cclan gen --write", why: "record the new stages"})
		}
		notes = append(notes, fmt.Sprintf("(%s) is installed from scratch: once it has rebooted, its hosts make their city DIDs; run `cclan city found <city> --write` for each, then `cclan up --write`",
			strings.Join(fresh, ", ")))
	}
	return steps, notes, nil
}

// endpointsOf lists what an owner serves: its portal and apps, and for a
// city the address it answers on.
func endpointsOf(repo *spec.Repo, o *spec.Owner) []string {
	var out []string
	if city := repo.City(o.Name); o.Kind == spec.KindCity && city != nil && city.Node != nil {
		out = append(out, city.URL())
	}
	b := o.Blocks
	if b.Portal != nil {
		out = append(out, "https://"+b.Portal.Hostname)
	}
	for _, a := range b.Apps {
		if a.Hostname != "" {
			out = append(out, "https://"+a.Hostname)
		}
	}
	return out
}

// behindUpstream counts commits on the upstream branch that HEAD lacks, as
// of the last fetch. Two operators deploying from diverged checkouts would
// overwrite each other's nodes; the repo is the one place to agree.
func behindUpstream(c *Ctx, root string) int {
	out, err := c.Runner.Output(c.Context, clan.Cmd{Name: "git", Args: []string{"-C", root, "rev-list", "--count", "HEAD..@{u}"}})
	if err != nil {
		return 0
	}
	n := 0
	fmt.Sscan(strings.TrimSpace(string(out)), &n)
	return n
}

// selectedMachines are the machines a selection deploys: its owners' own,
// and the node each selected city lives on (a shared node is a commons
// machine, so `cclan up tokyo` updates the node that serves tokyo).
func selectedMachines(repo *spec.Repo, sel selection) []*spec.Machine {
	seen := map[string]bool{}
	var out []*spec.Machine
	add := func(m *spec.Machine) {
		if m != nil && !seen[m.ID] {
			seen[m.ID] = true
			out = append(out, m)
		}
	}
	for _, m := range sortedMachines(sel.owners(repo)) {
		add(m)
	}
	for _, c := range sel.cities {
		if c.Node != nil {
			add(c.Node.Host())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// portalMachine is the commons machine that serves the portal, or nil.
func portalMachine(repo *spec.Repo) *spec.Machine {
	p := repo.Federation.Commons.Blocks.Portal
	if p == nil {
		return nil
	}
	return repo.Federation.Commons.Machine(p.Machine)
}

// registryMachine is the portal machine when a selection of cities does not
// already deploy it: the registry it publishes changes with every city.
func registryMachine(repo *spec.Repo, sel selection, machines []*spec.Machine) *spec.Machine {
	m := portalMachine(repo)
	if m == nil || sel.commons || len(sel.cities) == 0 {
		return nil
	}
	for _, x := range machines {
		if x.ID == m.ID {
			return nil
		}
	}
	return m
}
