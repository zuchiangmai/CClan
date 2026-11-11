package cli

import (
	"errors"
	"flag"
	"fmt"
	"regexp"
	"strings"

	"github.com/zuchiangmai/cclan/internal/clan"
	"github.com/zuchiangmai/cclan/internal/probe"
	"github.com/zuchiangmai/cclan/internal/spec"
)

var sunsetCmd = &command{
	name:    "sunset",
	args:    "{city}",
	summary: "Backs up and archives a pop-up city after its window closes",
	about: "Counts the city's residents (their visas, stamps and gardens are signed records\n" +
		"they keep), takes a final `clan backups create` of the node the city lives on, sets\n" +
		"status = \"archived\" in the city file and regenerates cclan/. The city's domains\n" +
		"leave its node's Caddy; on a shared node its records stay where they are. A\n" +
		"dedicated machine leaves the inventory: delete it once the backup is verified.",
	example: []string{"cclan sunset lanna", "cclan sunset lanna --write"},
	write:   true,
	flags: func(fs *flag.FlagSet) {
		fs.Bool("force", false, "archive a city that is still open, or a permanent one")
		fs.Bool("skip-backup", false, "do not take a final backup")
	},
	run: runSunset,
}

var reStatus = regexp.MustCompile(`^status\s*=`)

// setStatus rewrites the city table's status key, keeping everything else.
func setStatus(data []byte, status string) ([]byte, error) {
	lines := strings.Split(string(data), "\n")
	start := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "[city]" {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, errors.New("no [city] table found")
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
			end = i
			break
		}
	}
	line := "status = " + fmt.Sprintf("%q", status)
	for i := start + 1; i < end; i++ {
		if reStatus.MatchString(strings.TrimSpace(lines[i])) {
			lines[i] = line
			return []byte(strings.Join(lines, "\n")), nil
		}
	}
	insert := start + 1
	for i := start + 1; i < end; i++ {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "kind") {
			insert = i + 1
		}
	}
	lines = append(lines[:insert], append([]string{line}, lines[insert:]...)...)
	return []byte(strings.Join(lines, "\n")), nil
}

func runSunset(c *Ctx, fs *flag.FlagSet, args []string) error {
	repo, err := c.Repo()
	if err != nil {
		return err
	}
	city, err := oneCity(repo, args, "cclan sunset {city}")
	if err != nil {
		return err
	}
	force := fs.Lookup("force").Value.String() == "true"
	skipBackup := fs.Lookup("skip-backup").Value.String() == "true"
	phase := city.Phase(c.Now)
	switch {
	case phase == spec.PhaseArchived:
		return fmt.Errorf("(%s) is already archived", city.Name)
	case city.Kind != spec.CityPopup && !force:
		return fmt.Errorf("(%s) is a permanent city; pass --force to archive it anyway", city.Name)
	case phase != spec.PhaseSunset && phase != spec.PhaseDraft && !force:
		return fmt.Errorf("(%s) is %s (%s); pass --force to archive it early", city.Name, phase, city.WindowNote(c.Now))
	}

	data, err := readRepoFile(repo.Root, city.File)
	if err != nil {
		return err
	}
	edited, err := setStatus(data, spec.StatusArchived)
	if err != nil {
		return fmt.Errorf("%s: %w", city.File, err)
	}
	after, err := spec.LoadWith(repo.Root, map[string][]byte{city.File: edited})
	if err != nil {
		return fmt.Errorf("archiving (%s) would leave the specs invalid: %w", city.Name, err)
	}
	_, states, err := compiled(repo.Root, after)
	if err != nil {
		return err
	}

	u := c.UI
	u.Header("sunset " + city.Name)
	u.Println()
	if city.Node != nil && city.ID != "" {
		var d struct {
			Here *struct {
				Members int `json:"members"`
			} `json:"here"`
		}
		if err := getJSON(c, city.URL()+"/hub/_door", &d); err == nil && d.Here != nil {
			u.Printf("(%s) %s on %s\n", city.Name, plural(d.Here.Members, "resident", "residents"), city.URL())
		} else if err != nil {
			u.Printf("(%s) could not ask the door: %s\n", city.Name, probe.Short(err))
		}
		u.Println(u.Dim("visas, stamps and gardens are signed records the residents keep; an allied city's server keeps a mirror of the city's tags"))
		u.Println()
	}
	var steps []step
	backups := repo.Federation.Commons.Blocks.Backup != nil && (city.Blocks.Backup == nil || city.Blocks.Backup.Enable)
	if backups && !skipBackup {
		var machines []*spec.Machine
		if city.Node != nil && city.Node.Host() != nil {
			machines = append(machines, city.Node.Host())
		}
		for _, m := range city.Machines {
			if city.Node == nil || m != city.Node.Host() {
				machines = append(machines, m)
			}
		}
		for _, m := range machines {
			if installed(repo.Root, m.ID) || hasHardware(repo.Root, m.ID) {
				steps = append(steps, cmdStep(clan.BackupsCreate(m.ID)))
			}
		}
	}
	steps = append(steps, step{text: fmt.Sprintf("set status = \"archived\" in %s", city.File), why: "the city leaves the inventory"})
	steps = append(steps, step{gen: true, text: "cclan gen --write", why: "regenerate without the city"})
	switch {
	case city.Node != nil && city.Node.Shared():
		steps = append(steps, step{text: "cclan up commons --write", why: "then: take its domains off " + city.Node.Name + ", update the registry", note: true})
	case city.Node != nil:
		steps = append(steps, step{text: "cclan up --write", why: "then: the other nodes stop cosigning its log, the registry drops it", note: true})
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
		env, _ = clan.AgeIdentityEnv(c.Home)
	}
	for i, s := range steps {
		u.Println()
		u.Printf("%s %s\n", u.Dim(fmt.Sprintf("[%d/%d]", i+1, len(steps))), u.Cmd(s.text))
		switch {
		case s.note:
			u.Println(u.Dim("run it after reviewing the commit"))
		case s.gen:
			if err := writeStates(repo.Root, states); err != nil {
				return err
			}
		case s.cmd.Name == "":
			if err := writeFile(repo.Root, city.File, edited); err != nil {
				return err
			}
		default:
			cmd := s.cmd
			cmd.Env = env
			if err := c.Runner.Run(c.Context, cmd); err != nil {
				return fmt.Errorf("step %d failed, nothing was archived: %w", i+1, err)
			}
		}
	}
	u.Println()
	u.Printf("(%s) archived\n", city.Name)
	if len(city.Machines) > 0 {
		u.Printf("delete %s at the provider once the backups are verified, then commit\n", strings.Join(machineIDs(&city.Owner), ", "))
	}
	return nil
}
