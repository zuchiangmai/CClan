package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kurtpan666/cclan/internal/compile"
	"github.com/kurtpan666/cclan/internal/scaffold"
	"github.com/kurtpan666/cclan/internal/spec"
)

var initCmd = &command{
	name:    "init",
	args:    "[dir]",
	summary: "Scaffolds a federation repo: flake.nix, clan.nix, cclan.toml",
	about: "Writes the federation template into dir (default: the current directory) with your\n" +
		"ssh key as the first operator, then compiles cclan/clan.json from it.",
	example: []string{
		"cclan init zuzalu --name zuzalu --domain zuzalu.ink --write",
	},
	write: true,
	flags: func(fs *flag.FlagSet) {
		fs.String("name", "", "federation name, also the clan name (default: the directory name)")
		fs.String("domain", "", "public domain of the federation's commons")
		fs.String("display", "", "display name")
		fs.String("operator", "", "your name as an operator (default: $USER)")
		fs.String("ssh", "", "your ssh public key or a path to it (default: ~/.ssh/id_ed25519.pub)")
	},
	run: runInit,
}

func runInit(c *Ctx, fs *flag.FlagSet, args []string) error {
	dir := c.Dir
	if len(args) > 1 {
		return errors.New("usage: cclan init [dir]")
	}
	if len(args) == 1 {
		dir = filepath.Join(c.Dir, args[0])
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(abs, spec.FederationFile)); err == nil {
		return fmt.Errorf("(%s) already has a %s", abs, spec.FederationFile)
	}
	get := func(n string) string { return fs.Lookup(n).Value.String() }
	name := get("name")
	if name == "" {
		name = sanitize(filepath.Base(abs))
	}
	domain := get("domain")
	if domain == "" {
		return errors.New("--domain is required: the public domain of the federation, e.g. zuzalu.ink")
	}
	key := defaultKey(c.Home)
	if v := get("ssh"); v != "" {
		if key, err = readKey(c.Home, v); err != nil {
			return err
		}
	}
	operator := get("operator")
	if operator == "" {
		operator = sanitize(c.User)
	}
	files, err := scaffold.InitFiles(scaffold.InitOptions{
		Name: name, Display: get("display"), Domain: domain, Operator: operator, SSH: key,
	})
	if err != nil {
		return err
	}

	// Compile the fresh federation so cclan/clan.json matches cclan.toml.
	tmp, err := os.MkdirTemp("", "cclan-init")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for rel, data := range files {
		if err := writeFile(tmp, rel, data); err != nil {
			return err
		}
	}
	repo, err := spec.Load(tmp)
	if err != nil {
		var ps spec.Problems
		if errors.As(err, &ps) {
			return fmt.Errorf("the new cclan.toml would not be valid:\n%s", ps.Error())
		}
		return err
	}
	a, err := compile.Compile(repo)
	if err != nil {
		return err
	}
	gen, err := a.Files()
	if err != nil {
		return err
	}
	for rel, data := range gen {
		files[rel] = data
	}

	var paths []string
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	u := c.UI
	if !c.Write {
		u.Printf("(%s) would write:\n", name)
		for _, p := range paths {
			u.Println("    " + filepath.Join(dir, p))
		}
		if key == "" {
			u.Warn("no ~/.ssh/id_ed25519.pub found; set --ssh or edit [[operators]] afterwards")
		}
		u.Notice()
		return nil
	}
	for _, p := range paths {
		if err := writeFile(abs, p, files[p]); err != nil {
			return err
		}
	}
	u.Printf("(%s) federation written to %s\n", name, abs)
	u.Println()
	u.Println("next:")
	u.Example("cd "+dir+" && git init && git add -A", "")
	u.Example("cclan city new <name> --domain <domain> --host <ip> --write", "")
	return nil
}

var cityCmd = &command{
	name:    "city",
	summary: "Declare and inspect city-states",
	about: "A city-state is one file, cities/<name>.toml: its domain, stewards, machines\n" +
		"and the blocks they run. Pop-up cities also have a window: when they open and close.",
	subs: []*command{cityLsCmd, cityNewCmd, cityShowCmd},
}

var cityLsCmd = &command{
	name:    "ls",
	summary: "Lists cities with their phase, window, domain, machines and blocks",
	run: func(c *Ctx, _ *flag.FlagSet, _ []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		type row struct {
			Name     string   `json:"name"`
			Kind     string   `json:"kind"`
			Phase    string   `json:"phase"`
			Window   string   `json:"window"`
			Domain   string   `json:"domain"`
			Machines []string `json:"machines"`
			Blocks   []string `json:"blocks"`
		}
		var rows []row
		commons := &repo.Federation.Commons
		if len(commons.Machines) > 0 || len(blockNames(commons)) > 0 {
			rows = append(rows, row{"commons", "commons", "live", "", repo.Federation.Domain, machineIDs(commons), blockNames(commons)})
		}
		for _, city := range repo.Cities {
			rows = append(rows, row{city.Name, city.Kind, string(city.Phase(c.Now)), city.WindowNote(c.Now), city.Domain, machineIDs(&city.Owner), blockNames(&city.Owner)})
		}
		if c.JSON {
			return c.UI.JSON(rows)
		}
		if len(repo.Cities) == 0 {
			c.UI.Println("no cities yet, declare one with `cclan city new <name> --domain <domain>`")
			return nil
		}
		var table [][]string
		for _, r := range rows {
			blocks := strings.Join(r.Blocks, " ")
			if blocks == "" {
				blocks = "-"
			}
			table = append(table, []string{r.Name, r.Kind, c.UI.Status(r.Phase), dash(r.Window), r.Domain, fmt.Sprint(len(r.Machines)), blocks})
		}
		c.UI.Table([]string{"Name", "Kind", "Phase", "Window", "Domain", "Machines", "Blocks"}, table)
		return nil
	},
}

func machineIDs(o *spec.Owner) []string {
	out := []string{}
	for _, m := range o.Machines {
		out = append(out, m.ID)
	}
	return out
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

var cityNewCmd = &command{
	name:    "new",
	args:    "{name}",
	summary: "Declares a city-state in cities/{name}.toml",
	about: "Nothing is deployed: the file is the declaration. Review it, run `cclan plan`,\n" +
		"then `cclan up {name} --write`. Your ssh key becomes the city's first steward.",
	example: []string{
		"cclan city new 4seas --domain 4seas.xyz --host 203.0.113.10 --timezone Asia/Bangkok --write",
		"cclan city new lanna --domain lanna.zuzalu.ink --popup --opens 2027-01-10 --closes 2027-03-10 --write",
	},
	write: true,
	flags: func(fs *flag.FlagSet) {
		fs.String("domain", "", "the city's domain; handles live under it (required)")
		fs.String("display", "", "display name")
		fs.Bool("popup", false, "a pop-up city with a window (needs --opens and --closes)")
		fs.String("opens", "", "first day of a pop-up city, YYYY-MM-DD")
		fs.String("closes", "", "last day of a pop-up city, YYYY-MM-DD")
		fs.String("timezone", "UTC", "IANA time zone")
		fs.String("location", "", "where the city is, e.g. \"Chiang Mai, TH\"")
		fs.String("summary", "", "one line about the city")
		fs.String("locales", "en", "comma separated language tags")
		fs.String("host", "", "public address of the city's first machine")
		fs.String("provider", "", "hosting provider of that machine")
		fs.String("region", "", "region of that machine")
		fs.String("invites", "required", "PDS sign-up: required or open")
		fs.String("steward", "", "the first steward's name (default: $USER)")
		fs.String("ssh", "", "the first steward's ssh key or a path to it (default: ~/.ssh/id_ed25519.pub)")
		fs.Bool("no-steward", false, "declare the city without a steward")
	},
	run: runCityNew,
}

func runCityNew(c *Ctx, fs *flag.FlagSet, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: cclan city new {name} --domain {domain}")
	}
	name := args[0]
	get := func(n string) string { return fs.Lookup(n).Value.String() }
	if !spec.ValidName(name) {
		return fmt.Errorf("(%s) is not a valid city name: lowercase letters, digits and dashes", name)
	}
	root, err := c.Root()
	if err != nil {
		return err
	}
	rel := spec.CitiesDir + "/" + name + ".toml"
	if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
		return fmt.Errorf("(%s) already exists: %s", name, rel)
	}
	if get("domain") == "" {
		return errors.New("--domain is required, e.g. --domain lanna.zuzalu.ink")
	}
	o := scaffold.CityOptions{
		Name: name, Display: get("display"), Domain: get("domain"), Kind: spec.CityPermanent,
		Timezone: get("timezone"), Location: get("location"), Summary: get("summary"),
		Host: get("host"), Provider: get("provider"), Region: get("region"), Invites: get("invites"),
	}
	for _, l := range strings.Split(get("locales"), ",") {
		if l = strings.TrimSpace(l); l != "" {
			o.Locales = append(o.Locales, l)
		}
	}
	if get("popup") == "true" {
		o.Kind = spec.CityPopup
		o.Opens, o.Closes = get("opens"), get("closes")
		if o.Opens == "" || o.Closes == "" {
			return errors.New("--popup needs --opens and --closes, YYYY-MM-DD")
		}
	} else if get("opens") != "" || get("closes") != "" {
		return errors.New("--opens and --closes need --popup")
	}
	if get("no-steward") != "true" {
		o.Steward = get("steward")
		if o.Steward == "" {
			o.Steward = sanitize(c.User)
		}
		o.StewardSSH = defaultKey(c.Home)
		if v := get("ssh"); v != "" {
			if o.StewardSSH, err = readKey(c.Home, v); err != nil {
				return err
			}
		}
	}
	data, err := scaffold.City(o)
	if err != nil {
		return err
	}

	// Validate the whole repo with the new city in it before writing.
	repo, err := spec.LoadWith(root, map[string][]byte{rel: data})
	if err != nil {
		var ps spec.Problems
		if errors.As(err, &ps) {
			return fmt.Errorf("(%s) would not be valid:\n%s", name, ps.Error())
		}
		return err
	}
	u := c.UI
	if !c.Write {
		u.Printf("(%s) would write %s:\n\n", name, rel)
		u.Printf("%s", data)
		if o.StewardSSH == "" && get("no-steward") != "true" {
			u.Warn("no ~/.ssh/id_ed25519.pub found: the city has no steward, pass --ssh to add one")
		}
		u.Notice()
		return nil
	}
	if err := writeFile(root, rel, data); err != nil {
		return err
	}
	city := repo.City(name)
	u.Printf("(%s) city written to %s\n", name, rel)
	u.Printf("(%s) phase %s, %s\n", name, u.Status(string(city.Phase(c.Now))), dash(city.WindowNote(c.Now)))
	u.Println()
	u.Println("next:")
	u.Example("cclan plan "+name, "")
	u.Example("cclan up "+name+" --write", "")
	return nil
}

var cityShowCmd = &command{
	name:    "show",
	args:    "{name}",
	summary: "Shows everything cclan knows about one city",
	run: func(c *Ctx, _ *flag.FlagSet, args []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		city, err := oneCity(repo, args, "cclan city show {name}")
		if err != nil {
			return err
		}
		reg := compile.BuildRegistry(repo)
		if c.JSON {
			for _, rc := range reg.Cities {
				if rc.Name == city.Name {
					return c.UI.JSON(rc)
				}
			}
		}
		u := c.UI
		u.Header(city.Name)
		u.Println()
		kv := [][2]string{
			{"display", city.Display},
			{"domain", city.Domain},
			{"kind", city.Kind},
			{"phase", u.Status(string(city.Phase(c.Now)))},
			{"window", dash(city.WindowNote(c.Now))},
			{"timezone", city.Timezone},
		}
		if city.Location != "" {
			kv = append(kv, [2]string{"location", city.Location})
		}
		if city.Summary != "" {
			kv = append(kv, [2]string{"summary", city.Summary})
		}
		var stewards []string
		for _, s := range city.Stewards {
			stewards = append(stewards, s.Name)
		}
		kv = append(kv, [2]string{"stewards", dash(strings.Join(stewards, ", "))})
		for _, m := range city.Machines {
			where := m.Target()
			if where == "" {
				where = "no public host, reached over iroh"
			}
			extra := strings.TrimSpace(m.Provider + " " + m.Region)
			if extra != "" {
				where += " (" + extra + ")"
			}
			kv = append(kv, [2]string{"machine", m.ID + "  " + where})
		}
		b := city.Blocks
		if p := b.PDS; p != nil {
			kv = append(kv, [2]string{"pds", fmt.Sprintf("https://%s  handles %s  invites %s", p.Hostname, strings.Join(p.Handles, " "), p.Invites)})
		}
		if p := b.Portal; p != nil {
			src := "page from [city]"
			if p.Root != "" {
				src = p.Root
			} else if p.Redirect != "" {
				src = "redirect to " + p.Redirect
			}
			kv = append(kv, [2]string{"portal", fmt.Sprintf("https://%s  %s", p.Hostname, src)})
		}
		for _, a := range b.Apps {
			v := a.Image
			if a.Hostname != "" {
				v = "https://" + a.Hostname + "  " + a.Image
			}
			kv = append(kv, [2]string{"app " + a.Name, v})
		}
		if fb := repo.Federation.Commons.Blocks.Backup; fb != nil && len(city.Machines) > 0 {
			if b.Backup != nil && !b.Backup.Enable {
				kv = append(kv, [2]string{"backups", "off"})
			} else {
				start := fb.StartAt
				if b.Backup != nil {
					start = b.Backup.StartAt
				}
				kv = append(kv, [2]string{"backups", fmt.Sprintf("to %s-%s at %s", repo.Federation.Name, fb.Machine, start)})
			}
		}
		if city.Status == spec.StatusActive && len(city.Machines) > 0 {
			kv = append(kv, [2]string{"clan tag", compile.CityTag(city.Name)})
		}
		kv = append(kv, [2]string{"file", city.File})
		u.KV(kv)
		return nil
	},
}
