package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/kurtpan666/cclan/internal/clan"
	"github.com/kurtpan666/cclan/internal/spec"
)

var upCmd = &command{
	name:    "up",
	args:    "[city...]",
	summary: "Generates, then lets clan create secrets and deploy",
	about: "In order: `cclan gen`; with --install, for machines clan has not installed yet:\n" +
		"init-hardware-config, a disk layout and `clan machines install`; then\n" +
		"`clan vars generate` and `clan machines update` for the rest. Every step is\n" +
		"printed before it runs. `commons` selects the federation's own machines.",
	example: []string{
		"cclan up 4seas --write",
		"cclan up lanna --install --write # => https://pol.lanna.zuzalu.ink",
		"cclan up commons --write",
	},
	write: true,
	flags: func(fs *flag.FlagSet) {
		fs.Bool("install", false, "install machines clan has not installed yet (wipes their disks)")
		fs.Bool("force", false, "deploy cities whose window has closed")
	},
	run: runUp,
}

type step struct {
	cmd  clan.Cmd
	gen  bool // cclan's own `gen --write`
	text string
	why  string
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
				notes = append(notes, fmt.Sprintf("(%s) has no machines yet, add [machines.*] to cities/%s.toml", city.Name, city.Name))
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
	if len(steps) == 0 {
		u.Println("nothing to run")
		return nil
	}
	var rows [][]string
	for i, s := range steps {
		rows = append(rows, []string{fmt.Sprint(i + 1), u.Cmd(s.text), s.why})
	}
	u.Table([]string{"#", "Run", "Why"}, rows)
	if !c.Write {
		u.Notice()
		return nil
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
	for _, o := range sel.owners(repo) {
		for _, e := range endpointsOf(o) {
			u.Println(u.Dim("# => ") + e)
		}
	}
	return nil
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
	for _, m := range sortedMachines(sel.owners(repo)) {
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
		case hasHardware(repo.Root, m.ID):
			update = append(update, m.ID)
		default:
			notes = append(notes, fmt.Sprintf("(%s) is not installed yet, add --install to install it (wipes its disk)", m.ID))
		}
	}
	if len(update) > 0 {
		steps = append(steps, cmdStep(clan.VarsGenerate(update)), cmdStep(clan.Update(update)))
	}
	return steps, notes, nil
}

// endpointsOf lists an owner's public URLs.
func endpointsOf(o *spec.Owner) []string {
	var out []string
	b := o.Blocks
	if b.Portal != nil {
		out = append(out, "https://"+b.Portal.Hostname)
	}
	if b.PDS != nil {
		out = append(out, "https://"+b.PDS.Hostname)
	}
	if b.PLC != nil {
		out = append(out, "https://"+b.PLC.Hostname)
	}
	for _, a := range b.Apps {
		if a.Hostname != "" {
			out = append(out, "https://"+a.Hostname)
		}
	}
	return out
}
