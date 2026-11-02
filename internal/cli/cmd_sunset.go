package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/kurtpan666/cclan/internal/clan"
	"github.com/kurtpan666/cclan/internal/probe"
	"github.com/kurtpan666/cclan/internal/spec"
)

var sunsetCmd = &command{
	name:    "sunset",
	args:    "{city}",
	summary: "Backs up and archives a pop-up city after its window closes",
	about: "Counts the accounts on the city's PDS (citizens who want to keep their identity\n" +
		"move to another city's PDS first; their DID does not change), takes a final\n" +
		"`clan backups create` of every machine, sets status = \"archived\" in the city file\n" +
		"and regenerates cclan/. The machines leave the inventory; delete them at the\n" +
		"provider once the backups are verified.",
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
	if p := city.Blocks.PDS; p != nil {
		if n, err := countAccounts(c, "https://"+p.Hostname); err == nil {
			u.Printf("(%s) %s on https://%s\n", city.Name, plural(n, "account", "accounts"), p.Hostname)
			if n > 0 {
				u.Println(u.Dim("citizens who stay in the federation should migrate their account to another city's PDS first; their DID stays the same"))
			}
		} else {
			u.Printf("(%s) could not count accounts: %s\n", city.Name, probe.Short(err))
		}
		u.Println()
	}

	var steps []step
	backups := repo.Federation.Commons.Blocks.Backup != nil && (city.Blocks.Backup == nil || city.Blocks.Backup.Enable)
	if backups && !skipBackup {
		for _, m := range city.Machines {
			if installed(repo.Root, m.ID) || hasHardware(repo.Root, m.ID) {
				steps = append(steps, cmdStep(clan.BackupsCreate(m.ID)))
			}
		}
	}
	steps = append(steps, step{text: fmt.Sprintf("set status = \"archived\" in %s", city.File), why: "the city leaves the inventory"})
	steps = append(steps, step{gen: true, text: "cclan gen --write", why: "regenerate without the city"})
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

// countAccounts pages through com.atproto.sync.listRepos.
func countAccounts(c *Ctx, base string) (int, error) {
	n, cursor := 0, ""
	for page := 0; page < 100; page++ {
		u := base + "/xrpc/com.atproto.sync.listRepos?limit=1000"
		if cursor != "" {
			u += "&cursor=" + url.QueryEscape(cursor)
		}
		req, err := http.NewRequestWithContext(c.Context, http.MethodGet, u, nil)
		if err != nil {
			return 0, err
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return 0, err
		}
		var res struct {
			Cursor string            `json:"cursor"`
			Repos  []json.RawMessage `json:"repos"`
		}
		err = json.NewDecoder(resp.Body).Decode(&res)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return 0, fmt.Errorf("%s", resp.Status)
		}
		if err != nil {
			return 0, err
		}
		n += len(res.Repos)
		if res.Cursor == "" || len(res.Repos) == 0 {
			return n, nil
		}
		cursor = res.Cursor
	}
	return n, nil
}
