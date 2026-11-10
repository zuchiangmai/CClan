package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kurtpan666/cclan/internal/clan"
	"github.com/kurtpan666/cclan/internal/compile"
	"github.com/kurtpan666/cclan/internal/scaffold"
	"github.com/kurtpan666/cclan/internal/spec"
)

var initCmd = &command{
	name:    "init",
	args:    "[dir]",
	summary: "Scaffolds a federation repo: flake.nix, clan.nix, cclan.toml",
	about: "Writes the federation template into dir (default: the current directory) with your\n" +
		"ssh key as the first operator, then compiles cclan/clan.json from it. The flake\n" +
		"takes sibian-os as an input; --sibian points it at your checkout or mirror.",
	example: []string{
		"cclan init zuzalu --name zuzalu --domain zuzalu.ink --write",
		"cclan init zuzalu --domain zuzalu.ink --sibian git+file:///home/me/src/sibian-os --write",
	},
	write: true,
	flags: func(fs *flag.FlagSet) {
		fs.String("name", "", "federation name, also the clan name (default: the directory name)")
		fs.String("domain", "", "the federation's domain: the order site, and the parent of city subdomains")
		fs.String("display", "", "display name")
		fs.String("operator", "", "your name as an operator (default: $USER)")
		fs.String("ssh", "", "your ssh public key or a path to it (default: ~/.ssh/id_ed25519.pub)")
		fs.String("sibian", "", "flake URL of the sibian-os source (default: its Radicle repository)")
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
		return errors.New("--domain is required: the federation's domain, e.g. zuzalu.ink")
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
		Name: name, Display: get("display"), Domain: domain, Operator: operator, SSH: key, Sibian: get("sibian"),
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
	u.Println("next: a machine for the commons and a shared node in cclan.toml, then")
	u.Example("cd "+dir+" && git init && git add -A", "")
	u.Example("cclan city new tokyo --name \"Tokyo\" --founder <id> --write", "https://tokyo."+domain)
	return nil
}

var cityCmd = &command{
	name:    "city",
	summary: "Declare and follow city-states",
	about: "A city-state is one file, cities/<name>.toml: a zuzalu.ink order (name, subdomain,\n" +
		"apps, hosting, founder) and where it runs. A shared city lives on a node of\n" +
		"cclan.toml; a dedicated city brings its own machine and node.",
	subs: []*command{cityLsCmd, cityNewCmd, cityShowCmd, cityFounderCmd, cityFoundCmd},
}

var cityLsCmd = &command{
	name:    "ls",
	summary: "Lists cities with their stage, node, phase and domain",
	run: func(c *Ctx, _ *flag.FlagSet, _ []string) error {
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		reg := compile.BuildRegistry(repo)
		if c.JSON {
			return c.UI.JSON(reg.Cities)
		}
		if len(repo.Cities) == 0 {
			c.UI.Println("no cities yet, see `cclan city new -h`")
			return nil
		}
		var table [][]string
		for i, city := range repo.Cities {
			rc := reg.Cities[i]
			where := nodeLabel(city)
			table = append(table, []string{
				city.Name, c.UI.Status(string(rc.Stage)), where, c.UI.Status(string(city.Phase(c.Now))),
				dash(city.WindowNote(c.Now)), city.Domain, city.Plan,
			})
		}
		c.UI.Table([]string{"Name", "Stage", "Node", "Phase", "Window", "Domain", "Plan"}, table)
		return nil
	},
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
	summary: "Declares a city-state in cities/{name}.toml, from flags or a zuzalu.ink order",
	about: "{name} is the subdomain: the city answers on {name}.<federation domain> unless\n" +
		"--domain says otherwise. Shared cities are placed on the node of their region with\n" +
		"the most room, or on --node. Nothing is deployed: review the file, `cclan plan`,\n" +
		"then `cclan up {name} --write`. --from reads an order as zuzalu.ink submits it\n" +
		"(name, sub, about, lang, plan, apps, hosting, region, founder, contact, note).",
	example: []string{
		"cclan city new tokyo --name \"Zuzalu Tokyo\" --plan village --founder 733dcf... --write # => https://tokyo.zuzalu.ink",
		"cclan city new lanna --popup --opens 2027-01-10 --closes 2027-03-10 --region sg --write",
		"cclan city new chiangmai --dedicated --host 203.0.113.10 --domain zuchiangmai.com --write",
		"cclan city new --from order.json --write",
	},
	write: true,
	flags: func(fs *flag.FlagSet) {
		fs.String("from", "", "a zuzalu.ink order as JSON: a file, or - for stdin")
		fs.String("name", "", "the community's name, e.g. \"Zuzalu Tokyo\"")
		fs.String("about", "", "one line: what the community is and where")
		fs.String("lang", "", "the community's main language (default: en)")
		fs.String("domain", "", "the city's domain (default: {name}.<federation domain>)")
		fs.String("alias", "", "more domains that open the city, comma separated")
		fs.String("plan", "", "gathering, village or minimal (default: gathering)")
		fs.String("apps", "", "apps to add or drop from the plan, e.g. +sola,-tape, or a full list")
		fs.String("founder", "", "identity number (64 hex) of the person who founds the city")
		fs.String("contact", "", "the organizer's email or Telegram, kept out of the registry")
		fs.String("note", "", "expected size, dates, special needs")
		fs.String("order", "", "zuzalu.ink order id")
		fs.Bool("popup", false, "a pop-up city with a window (needs --opens and --closes)")
		fs.String("opens", "", "first day of a pop-up city, YYYY-MM-DD")
		fs.String("closes", "", "last day of a pop-up city, YYYY-MM-DD")
		fs.String("timezone", "UTC", "IANA time zone")
		fs.String("location", "", "where the city is, e.g. \"Chiang Mai, TH\"")
		fs.String("node", "", "shared hosting on this node of cclan.toml")
		fs.String("region", "", "data center region; picks the shared node")
		fs.Bool("dedicated", false, "a node of its own on its own machine")
		fs.String("host", "", "dedicated: public address of the city's machine")
		fs.String("provider", "", "dedicated: hosting provider of that machine")
		fs.String("disk", "", "dedicated: install disk, /dev/disk/by-id/...")
		fs.String("steward", "", "dedicated: the first steward's name (default: $USER)")
		fs.String("ssh", "", "dedicated: the first steward's ssh key (default: ~/.ssh/id_ed25519.pub)")
		fs.Bool("no-steward", false, "dedicated: declare the city without a steward")
	},
	run: runCityNew,
}

// order is what zuzalu.ink's wizard submits (new.js, values()).
type order struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Sub     string   `json:"sub"`
	About   string   `json:"about"`
	Lang    string   `json:"lang"`
	Plan    string   `json:"plan"`
	Apps    []string `json:"apps"`
	Hosting string   `json:"hosting"`
	Region  string   `json:"region"`
	Founder string   `json:"founder"`
	Later   bool     `json:"later"`
	Contact string   `json:"contact"`
	Note    string   `json:"note"`
}

func readOrder(c *Ctx, src string) (*order, error) {
	var r io.Reader
	if src == "-" {
		r = c.Stdin
	} else {
		f, err := os.Open(src)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r = f
	}
	var o order
	if err := json.NewDecoder(r).Decode(&o); err != nil {
		return nil, fmt.Errorf("--from: not a zuzalu.ink order: %w", err)
	}
	return &o, nil
}

func runCityNew(c *Ctx, fs *flag.FlagSet, args []string) error {
	get := func(n string) string { return fs.Lookup(n).Value.String() }
	set := func(n string) bool {
		found := false
		fs.Visit(func(f *flag.Flag) { found = found || f.Name == n })
		return found
	}
	o := scaffold.CityOptions{Kind: spec.CityPermanent, Timezone: get("timezone"), Hosting: spec.HostShared}

	// An order fills the fields; flags given on the command line win.
	if src := get("from"); src != "" {
		ord, err := readOrder(c, src)
		if err != nil {
			return err
		}
		o.Name, o.Display, o.About, o.Lang = ord.Sub, ord.Name, ord.About, ord.Lang
		o.Plan, o.Apps, o.Region, o.Contact, o.Note, o.Order = ord.Plan, ord.Apps, ord.Region, ord.Contact, ord.Note, ord.ID
		if ord.Hosting == spec.HostDedicated {
			o.Hosting = spec.HostDedicated
		}
		if ord.Founder != "" && !ord.Later {
			o.Founders = []string{strings.ToLower(ord.Founder)}
		}
	}
	switch {
	case len(args) == 1:
		o.Name = args[0]
	case len(args) > 1 || o.Name == "":
		return errors.New("usage: cclan city new {name} [flags], or --from <order.json>")
	}
	if !spec.ValidSub(o.Name) {
		return fmt.Errorf("(%s) is not a valid city name: 3 to 30 lowercase letters, digits and single dashes", o.Name)
	}
	for flagName, field := range map[string]*string{
		"name": &o.Display, "about": &o.About, "lang": &o.Lang, "domain": &o.Domain, "contact": &o.Contact,
		"note": &o.Note, "order": &o.Order, "location": &o.Location, "region": &o.Region,
	} {
		if set(flagName) {
			*field = get(flagName)
		}
	}
	if v := get("alias"); v != "" {
		o.Aliases = splitList(v)
	}
	if v := get("founder"); v != "" {
		v = strings.ToLower(v)
		if !spec.ValidIdentity(v) {
			return fmt.Errorf("--founder (%s) is not an identity number: 64 hex digits, from Town hall › Identity", v)
		}
		o.Founders = []string{v}
	}

	// Apps: a plan, adjusted by +app,-app, or a full list.
	plan := o.Plan
	if set("plan") {
		plan = get("plan")
	}
	if plan == "" {
		plan = spec.DefaultPlan
	}
	apps := o.Apps
	if len(apps) == 0 {
		apps = nil // an order without apps takes its plan's
	}
	if plan != spec.PlanCustom {
		p, ok := spec.Presets[plan]
		if !ok {
			return fmt.Errorf("--plan (%s) must be gathering, village or minimal", plan)
		}
		if apps == nil {
			apps = append([]string{}, p...)
		}
	}
	if v := get("apps"); v != "" {
		apps = adjustApps(apps, v)
	}
	o.Apps = spec.SortApps(apps)
	o.Plan = spec.PlanOf(o.Apps)

	if get("popup") == "true" {
		o.Kind = spec.CityPopup
		o.Opens, o.Closes = get("opens"), get("closes")
		if o.Opens == "" || o.Closes == "" {
			return errors.New("--popup needs --opens and --closes, YYYY-MM-DD")
		}
	} else if get("opens") != "" || get("closes") != "" {
		return errors.New("--opens and --closes need --popup")
	}

	root, err := c.Root()
	if err != nil {
		return err
	}
	rel := spec.CitiesDir + "/" + o.Name + ".toml"
	if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
		return fmt.Errorf("(%s) already exists: %s", o.Name, rel)
	}
	repo, err := c.Repo()
	if err != nil {
		return err
	}

	if get("dedicated") == "true" {
		o.Hosting = spec.HostDedicated
	}
	if set("node") {
		o.Hosting = spec.HostShared
	}
	if o.Hosting == spec.HostDedicated {
		o.Host, o.Provider, o.Disk = get("host"), get("provider"), get("disk")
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
	} else {
		for _, f := range []string{"host", "provider", "disk", "steward", "ssh"} {
			if set(f) {
				return fmt.Errorf("--%s is for a dedicated city; add --dedicated, or leave it out for shared hosting", f)
			}
		}
		n, why, err := place(repo, get("node"), o.Region)
		if err != nil {
			return err
		}
		o.Node = n.Name
		if o.Region == "" {
			o.Region = n.Region
		}
		c.UI.Println(c.UI.Dim("placed on " + n.Name + ": " + why))
	}

	data, err := scaffold.City(o)
	if err != nil {
		return err
	}
	// Validate the whole repo with the new city in it before writing.
	next, err := spec.LoadWith(root, map[string][]byte{rel: data})
	if err != nil {
		var ps spec.Problems
		if errors.As(err, &ps) {
			return fmt.Errorf("(%s) would not be valid:\n%s", o.Name, ps.Error())
		}
		return err
	}
	u := c.UI
	if !c.Write {
		u.Printf("(%s) would write %s:\n\n", o.Name, rel)
		u.Printf("%s", data)
		if o.Hosting == spec.HostDedicated && o.StewardSSH == "" && get("no-steward") != "true" {
			u.Warn("no ~/.ssh/id_ed25519.pub found: the city has no steward, pass --ssh to add one")
		}
		warnCity(c, next, next.City(o.Name))
		u.Notice()
		return nil
	}
	if err := writeFile(root, rel, data); err != nil {
		return err
	}
	city := next.City(o.Name)
	u.Printf("(%s) city written to %s\n", o.Name, rel)
	u.Printf("(%s) stage %s, on %s\n", o.Name, u.Status(string(city.Stage(installedIn(root)))), nodeLabel(city))
	u.Println()
	u.Println("next:")
	u.Example("cclan plan "+o.Name, "")
	u.Example("cclan up "+o.Name+" --write", city.URL())
	warnCity(c, next, city)
	return nil
}

func splitList(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// adjustApps applies "+a,-b" to apps, or replaces them with a plain list.
func adjustApps(apps []string, spec string) []string {
	items := splitList(spec)
	delta := len(items) > 0
	for _, it := range items {
		delta = delta && (strings.HasPrefix(it, "+") || strings.HasPrefix(it, "-"))
	}
	if !delta {
		return items
	}
	set := map[string]bool{}
	for _, a := range apps {
		set[a] = true
	}
	for _, it := range items {
		set[it[1:]] = it[0] == '+'
	}
	var out []string
	for a, on := range set {
		if on {
			out = append(out, a)
		}
	}
	return out
}

// place picks the shared node for a new city: the one named, or the node
// of the region with the most room left (then the fewest cities).
func place(repo *spec.Repo, name, region string) (*spec.Node, string, error) {
	nodes := repo.Federation.Nodes
	if len(nodes) == 0 {
		return nil, "", errors.New("no shared node in cclan.toml yet: declare [nodes.<name>], or use --dedicated --host <ip>")
	}
	room := func(n *spec.Node) int {
		if n.Capacity == 0 {
			return 1 << 30
		}
		return n.Capacity - len(repo.CitiesOn(n))
	}
	if name != "" {
		for _, n := range nodes {
			if n.Name == name {
				if room(n) <= 0 {
					return nil, "", fmt.Errorf("node (%s) is full (%d cities); raise its capacity or pick another", name, n.Capacity)
				}
				return n, "asked for", nil
			}
		}
		return nil, "", fmt.Errorf("--node (%s) is not a node in cclan.toml", name)
	}
	var fit []*spec.Node
	for _, n := range nodes {
		if (region == "" || n.Region == region) && room(n) > 0 {
			fit = append(fit, n)
		}
	}
	if len(fit) == 0 {
		var have []string
		for _, n := range nodes {
			have = append(have, fmt.Sprintf("%s (%s)", n.Name, dash(n.Region)))
		}
		return nil, "", fmt.Errorf("no shared node with room in region (%s); nodes: %s", dash(region), strings.Join(have, ", "))
	}
	sort.SliceStable(fit, func(i, j int) bool {
		a, b := room(fit[i]), room(fit[j])
		if a != b {
			return a > b
		}
		return len(repo.CitiesOn(fit[i])) < len(repo.CitiesOn(fit[j]))
	})
	why := "fewest cities"
	if region != "" {
		why = "region " + region + ", fewest cities"
	}
	return fit[0], why, nil
}

func nodeLabel(city *spec.City) string {
	if city.Node == nil {
		return "no node yet"
	}
	if city.Hosting == spec.HostDedicated {
		return "own node"
	}
	return "node " + city.Node.Name
}

func installedIn(root string) func(string) bool {
	return func(id string) bool { return compile.Installed(root, id) }
}

var cityShowCmd = &command{
	name:    "show",
	args:    "{name}",
	summary: "Shows one city: its order, its node and what happens next",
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
		var rc compile.RegistryCity
		for _, x := range reg.Cities {
			if x.Name == city.Name {
				rc = x
			}
		}
		if c.JSON {
			return c.UI.JSON(rc)
		}
		u := c.UI
		u.Header(city.Name)
		u.Println()
		kv := [][2]string{
			{"display", city.Display},
			{"url", city.URL()},
		}
		if len(city.Aliases) > 0 {
			kv = append(kv, [2]string{"aliases", strings.Join(city.Aliases, " ")})
		}
		if city.About != "" {
			kv = append(kv, [2]string{"about", city.About})
		}
		kv = append(kv,
			[2]string{"stage", u.Status(string(rc.Stage))},
			[2]string{"phase", u.Status(string(city.Phase(c.Now))) + "  " + dash(city.WindowNote(c.Now))},
			[2]string{"plan", city.Plan + "  " + strings.Join(city.Apps, " ")},
			[2]string{"lang", city.Lang},
			[2]string{"timezone", city.Timezone},
		)
		if city.Location != "" {
			kv = append(kv, [2]string{"location", city.Location})
		}
		kv = append(kv, [2]string{"hosting", nodeLabel(city)})
		if n := city.Node; n != nil {
			if m := n.Host(); m != nil {
				where := m.Target()
				if where == "" {
					where = "no public host"
				}
				kv = append(kv, [2]string{"machine", m.ID + "  " + where})
			}
			kv = append(kv, [2]string{"log", n.Origin})
		}
		kv = append(kv, [2]string{"founders", dash(strings.Join(shortIDs(city.Founders), " "))})
		kv = append(kv, [2]string{"city id", dash(city.ID)})
		if city.OrderID != "" {
			kv = append(kv, [2]string{"order", city.OrderID})
		}
		if city.Contact != "" {
			kv = append(kv, [2]string{"contact", city.Contact})
		}
		var stewards []string
		for _, s := range city.Stewards {
			stewards = append(stewards, s.Name)
		}
		if len(stewards) > 0 {
			kv = append(kv, [2]string{"stewards", strings.Join(stewards, ", ")})
		}
		for _, a := range city.Blocks.Apps {
			v := a.Image
			if a.Hostname != "" {
				v = "https://" + a.Hostname + "  " + a.Image
			}
			kv = append(kv, [2]string{"app " + a.Name, v})
		}
		kv = append(kv, [2]string{"file", city.File})
		u.KV(kv)
		if steps := nextSteps(city, rc.Stage); len(steps) > 0 {
			u.Println()
			u.Println("next:")
			for _, s := range steps {
				u.Println("  " + s)
			}
		}
		warnCity(c, repo, city)
		return nil
	},
}

// warnCity prints the warnings that concern one city.
func warnCity(c *Ctx, repo *spec.Repo, city *spec.City) {
	for _, w := range repo.Warnings() {
		if w.File == city.File {
			c.UI.Warn("%s", w.Msg)
		}
	}
}

func shortIDs(ids []string) []string {
	var out []string
	for _, id := range ids {
		if len(id) > 16 {
			id = id[:16] + "…"
		}
		out = append(out, id)
	}
	return out
}

// nextSteps tells who does what to move the city to its next stage. The
// founding happens in the browser, signed by the founder; nobody else can.
func nextSteps(city *spec.City, stage spec.Stage) []string {
	switch stage {
	case spec.StageDraft:
		if city.Hosting == spec.HostDedicated {
			return []string{fmt.Sprintf("operator: add [machines.node] with its host to %s", city.File)}
		}
		return []string{"operator: set hosting.node to a node of cclan.toml"}
	case spec.StageDeploying:
		return []string{fmt.Sprintf("operator: cclan up %s --install --write", city.Name)}
	case spec.StageReady:
		var out []string
		if len(city.Founders) == 0 {
			out = append(out, fmt.Sprintf("operator: cclan city founder %s <identity number> --write", city.Name))
		}
		out = append(out,
			fmt.Sprintf("founder:  open %s, sign in with your account (or create one, and save it)", city.URL()),
			"founder:  Embassy › Found a city",
			fmt.Sprintf("founder:  Embassy › Council › Foundations › Server › Add %s", city.URL()),
			fmt.Sprintf("operator: cclan city found %s --write, then cclan up %s --write", city.Name, city.Name),
		)
		return out
	}
	return nil
}

var cityFounderCmd = &command{
	name:    "founder",
	args:    "{name} {identity}",
	summary: "Sets who may found the city on its node (founders.txt)",
	about: "For orders sent with \"fill in after deployment\": once the node runs, the\n" +
		"organizer creates an identity there and hands over its number (64 hex, Town hall ›\n" +
		"Identity). `cclan up` then writes it to the node's founders.txt.",
	example: []string{"cclan city founder tokyo 733dcf9059c773ea9c902704980e1727d2dee7fe996ea7ad73d468c7bd99f7de --write"},
	write:   true,
	run: func(c *Ctx, _ *flag.FlagSet, args []string) error {
		if len(args) != 2 {
			return errors.New("usage: cclan city founder {name} {identity}")
		}
		repo, err := c.Repo()
		if err != nil {
			return err
		}
		city, err := oneCity(repo, args[:1], "cclan city founder {name} {identity}")
		if err != nil {
			return err
		}
		id := strings.ToLower(args[1])
		if !spec.ValidIdentity(id) {
			return fmt.Errorf("(%s) is not an identity number: 64 hex digits, from Town hall › Identity", args[1])
		}
		founders := append([]string{}, city.Founders...)
		for _, f := range founders {
			if f == id {
				c.UI.Printf("(%s) %s already may found the city\n", city.Name, id[:16])
				return nil
			}
		}
		founders = append(founders, id)
		return editCity(c, repo, city, "founders", tomlList(founders), "founder "+id[:16]+"… may found the city")
	},
}

var cityFoundCmd = &command{
	name:    "found",
	args:    "{name}",
	summary: "Records the city number once the founder has founded the city",
	about: "Asks the city's domain which city it is (/hub/_door), which works once the founder\n" +
		"has added the domain as the city's server (Embassy › Council › Foundations › Server);\n" +
		"otherwise asks the node over ssh for the cities its founders founded (sibian-cities).\n" +
		"The number goes into cities/{name}.toml: `cclan up` then writes home.txt on a\n" +
		"dedicated node (or a shared node whose home it is) and drops the founders from\n" +
		"founders.txt. --id records a number you already know.",
	example: []string{"cclan city found tokyo --write", "cclan city found tokyo --id a53344a5... --write"},
	write:   true,
	flags: func(fs *flag.FlagSet) {
		fs.String("id", "", "the city number (64 hex), when you know it")
	},
	run: runCityFound,
}

func runCityFound(c *Ctx, fs *flag.FlagSet, args []string) error {
	repo, err := c.Repo()
	if err != nil {
		return err
	}
	city, err := oneCity(repo, args, "cclan city found {name}")
	if err != nil {
		return err
	}
	u := c.UI
	id := strings.ToLower(fs.Lookup("id").Value.String())
	how := "--id"
	if id == "" {
		id, how, err = discoverCity(c, city)
		if err != nil {
			return err
		}
	}
	if !spec.ValidIdentity(id) {
		return fmt.Errorf("(%s) is not a city number: 64 hex digits", id)
	}
	if city.ID == id {
		u.Printf("(%s) already recorded as %s\n", city.Name, id[:16]+"…")
		return nil
	}
	if city.ID != "" {
		u.Warn("(%s) was recorded as %s, replacing it", city.Name, city.ID[:16]+"…")
	}
	u.Println(u.Dim("city number from " + how))
	return editCity(c, repo, city, "id", `"`+id+`"`, "city number "+id[:16]+"… recorded")
}

// discoverCity finds the number of a founded city: the city's own domain
// says which city it is once the founder pointed the city's server at it;
// before that, the node lists what its founders founded.
func discoverCity(c *Ctx, city *spec.City) (string, string, error) {
	type door struct {
		Here *struct {
			ID string `json:"id"`
		} `json:"here"`
	}
	var d door
	url := city.URL() + "/hub/_door"
	if err := getJSON(c, url, &d); err == nil && d.Here != nil && spec.ValidIdentity(d.Here.ID) {
		return d.Here.ID, url, nil
	}
	n := city.Node
	if n == nil || n.Host() == nil || n.Host().Target() == "" {
		return "", "", fmt.Errorf("(%s) has no reachable node; pass --id", city.Name)
	}
	m := n.Host()
	cmd := clan.Cmd{Name: "ssh", Args: []string{sshTarget(m), "sibian-cities"}}
	out, err := c.Runner.Output(c.Context, cmd)
	if err != nil {
		return "", "", fmt.Errorf("asking the node: %w; pass --id", err)
	}
	founders := map[string]bool{}
	for _, f := range city.Founders {
		founders[f] = true
	}
	var hits []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var rec struct {
			ID      string `json:"id"`
			Founder string `json:"founder"`
			Name    string `json:"name"`
		}
		if json.Unmarshal([]byte(line), &rec) != nil {
			continue
		}
		if founders[rec.Founder] || (len(founders) == 0 && strings.EqualFold(rec.Name, city.Display)) {
			hits = append(hits, rec.ID)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], cmd.String(), nil
	case 0:
		return "", "", fmt.Errorf("(%s) is not founded on %s yet: the founder opens %s and founds it in the Embassy", city.Name, m.ID, city.URL())
	}
	return "", "", fmt.Errorf("(%s): its founders founded %d cities on %s (%s); pass --id", city.Name, len(hits), m.ID, strings.Join(shortIDs(hits), ", "))
}

func getJSON(c *Ctx, url string, v any) error {
	req, err := http.NewRequestWithContext(c.Context, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "cclan")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v)
}

// editCity sets one key of the [city] table in the city's file, checks the
// whole repo with the change, and writes it with --write.
func editCity(c *Ctx, repo *spec.Repo, city *spec.City, key, value, done string) error {
	path := filepath.Join(repo.Root, filepath.FromSlash(city.File))
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	data := setTableKey(old, "city", key, value)
	if _, err := spec.LoadWith(repo.Root, map[string][]byte{city.File: data}); err != nil {
		return fmt.Errorf("(%s) would not be valid:\n%v", city.Name, err)
	}
	u := c.UI
	if !c.Write {
		u.Printf("(%s) would set %s = %s in %s\n", city.Name, key, value, city.File)
		u.Notice()
		return nil
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	u.Printf("(%s) %s\n", city.Name, done)
	u.Println()
	u.Println("next:")
	u.Example("cclan up "+city.Name+" --write", "")
	return nil
}
