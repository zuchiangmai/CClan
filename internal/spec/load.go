package spec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/zuchiangmai/cclan/internal/toml"
)

// FederationFile is the file that marks the root of a federation repo.
const FederationFile = "cclan.toml"

// CitiesDir holds one file per city.
const CitiesDir = "cities"

// Problem is one thing wrong with the specs, located in a file.
type Problem struct {
	File string
	Line int
	Msg  string
}

func (p Problem) String() string {
	switch {
	case p.File == "":
		return p.Msg
	case p.Line > 0:
		return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.Msg)
	}
	return p.File + ": " + p.Msg
}

// Problems is every problem found; it is an error when non-empty.
type Problems []Problem

func (ps Problems) Error() string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.String()
	}
	return strings.Join(out, "\n")
}

func (ps *Problems) add(file string, line int, format string, a ...any) {
	*ps = append(*ps, Problem{File: file, Line: line, Msg: fmt.Sprintf(format, a...)})
}

// ErrNotFound means no cclan.toml was found walking up from a directory.
var ErrNotFound = errors.New("no cclan.toml found here or in any parent directory, run `cclan init` first")

// Find walks up from dir to the directory holding cclan.toml.
func Find(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(abs, FederationFile)); err == nil {
			return abs, nil
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return "", ErrNotFound
		}
		abs = parent
	}
}

// Load reads cclan.toml and cities/*.toml under root and validates them.
// The repo is returned even when problems are found, so callers can still
// show what was understood; problems come back as a Problems error.
func Load(root string) (*Repo, error) { return LoadWith(root, nil) }

// LoadWith is Load with some files replaced or added before validation, keyed
// by repo-relative path ("cities/lanna.toml"). Commands use it to check a
// change before writing it.
func LoadWith(root string, overlay map[string][]byte) (*Repo, error) {
	var probs Problems
	repo := &Repo{Root: root}
	read := func(rel string) ([]byte, error) {
		if b, ok := overlay[rel]; ok {
			return b, nil
		}
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	}

	data, err := read(FederationFile)
	if err != nil {
		return nil, err
	}
	fed := parseFederation(FederationFile, data, &probs)
	repo.Federation = fed

	names := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join(root, CitiesDir, "*.toml"))
	for _, f := range files {
		names[filepath.ToSlash(filepath.Join(CitiesDir, filepath.Base(f)))] = true
	}
	for rel := range overlay {
		if strings.HasPrefix(rel, CitiesDir+"/") && strings.HasSuffix(rel, ".toml") {
			names[rel] = true
		}
	}
	for _, rel := range sortedKeys(names) {
		data, err := read(rel)
		if err != nil {
			probs.add(rel, 0, "%v", err)
			continue
		}
		if c := parseCity(rel, data, fed, &probs); c != nil {
			repo.Cities = append(repo.Cities, c)
		}
	}
	sort.Slice(repo.Cities, func(i, j int) bool { return repo.Cities[i].Name < repo.Cities[j].Name })

	if fed != nil {
		resolve(repo, &probs)
		validate(repo, &probs)
	}
	if len(probs) > 0 {
		return repo, probs
	}
	return repo, nil
}

// resolve links every city to the node that serves it.
func resolve(repo *Repo, probs *Problems) {
	for _, c := range repo.Cities {
		if c.Hosting != HostShared {
			continue
		}
		if c.NodeName == "" {
			probs.add(c.File, c.Lines["hosting"], "hosting.node is required for a shared city: name one of the [nodes.*] in cclan.toml (%s)", nodeNames(repo.Federation))
			continue
		}
		for _, n := range repo.Federation.Nodes {
			if n.Name == c.NodeName {
				c.Node = n
			}
		}
		if c.Node == nil {
			probs.add(c.File, c.Lines["hosting"], "hosting.node (%s) is not a node in cclan.toml (%s)", c.NodeName, nodeNames(repo.Federation))
		}
	}
}

func nodeNames(fed *Federation) string {
	var names []string
	for _, n := range fed.Nodes {
		names = append(names, n.Name)
	}
	if len(names) == 0 {
		return "none declared yet"
	}
	return strings.Join(names, ", ")
}

// ParseFederation decodes a federation file on its own (used by tests and init).
func ParseFederation(file string, data []byte) (*Federation, error) {
	var probs Problems
	f := parseFederation(file, data, &probs)
	if len(probs) > 0 {
		return f, probs
	}
	return f, nil
}

func parseFederation(file string, data []byte, probs *Problems) *Federation {
	doc, err := toml.Parse(file, data)
	if err != nil {
		addParseError(probs, file, err)
		return nil
	}
	r := &reader{doc: doc, probs: probs}
	root := r.root()
	checkVersion(root)

	fed := &Federation{File: file}
	f := root.child("federation")
	if f == nil {
		root.addf("", "missing [federation] table")
		f = r.empty("federation")
	}
	fed.Name = f.str("name", "")
	fed.Display = f.str("display", fed.Name)
	fed.Domain = f.str("domain", "")
	fed.InfraDomain = f.str("infra_domain", "")
	if fed.InfraDomain == "" && fed.Domain != "" {
		fed.InfraDomain = "infra." + fed.Domain
	}
	fed.Summary = f.str("summary", "")
	fed.ACMEEmail = f.str("acme_email", "")
	if fed.ACMEEmail == "" && fed.Domain != "" {
		fed.ACMEEmail = "hostmaster@" + fed.Domain
	}
	fed.Reserved = f.strList("reserved", nil)
	gone(f, "blocked", "federation.blocked was V0.2's blocked.txt; pol V0.3 cities moderate through their coordinators, remove it")
	switch {
	case fed.Name == "":
		f.addf("name", "federation.name is required")
	case !ValidName(fed.Name):
		f.addf("name", "federation.name (%s) must be lowercase letters, digits and dashes", fed.Name)
	}
	switch {
	case fed.Domain == "":
		f.addf("domain", "federation.domain is required")
	case !ValidDomain(fed.Domain):
		f.addf("domain", "federation.domain (%s) is not a valid domain", fed.Domain)
	}
	if fed.InfraDomain != "" && !ValidDomain(fed.InfraDomain) {
		f.addf("infra_domain", "federation.infra_domain (%s) is not a valid domain", fed.InfraDomain)
	}
	if fed.ACMEEmail != "" && !strings.Contains(fed.ACMEEmail, "@") {
		f.addf("acme_email", "federation.acme_email (%s) is not an email address", fed.ACMEEmail)
	}
	for _, n := range fed.Reserved {
		if !ValidName(n) {
			f.addf("reserved", "federation.reserved: (%s) must be lowercase letters, digits and dashes", n)
		}
	}
	fed.Lines = Lines{"federation": f.line(""), "name": f.line("name"), "domain": f.line("domain"), "reserved": f.line("reserved")}
	f.done()

	if sb := root.child("sibian"); sb != nil {
		sb.addf("", "[sibian] was V0.2 (sibian-os); spec version 3 runs pol V0.3, rename the table to [pol]")
	}
	pt := root.child("pol")
	if pt == nil {
		pt = r.empty("pol")
	}
	fed.Pol = Pol{
		Input:     pt.str("input", "pol"),
		Checkout:  pt.str("checkout", ""),
		NpmHash:   pt.str("npm_deps_hash", ""),
		Directory: strings.TrimRight(pt.str("directory", DefaultDirectory), "/"),
	}
	if h := fed.Pol.NpmHash; h != "" && !reSRI.MatchString(h) {
		pt.addf("npm_deps_hash", "pol.npm_deps_hash (%s) must be an SRI hash, sha256-...=", h)
	}
	if !reInput.MatchString(fed.Pol.Input) {
		pt.addf("input", "pol.input (%s) is not a flake input name", fed.Pol.Input)
	}
	if !validURL(fed.Pol.Directory) || !strings.HasPrefix(fed.Pol.Directory, "https://") {
		pt.addf("directory", "pol.directory (%s) must be the https:// address of a did:zu directory", fed.Pol.Directory)
	}
	fed.Lines["pol"] = pt.line("")
	pt.done()

	if w := root.child("witness"); w != nil {
		w.addf("", "[witness] was V0.2's transparency log; pol V0.3 keeps no node log, remove the table")
	}

	sec := root.child("secrets")
	if sec == nil {
		sec = r.empty("secrets")
	}
	fed.Secrets.Store = sec.str("store", "age")
	if fed.Secrets.Store != "age" && fed.Secrets.Store != "sops" {
		sec.addf("store", "secrets.store (%s) must be age or sops", fed.Secrets.Store)
	}
	sec.done()

	for _, p := range root.children("operators") {
		fed.Operators = append(fed.Operators, readPerson(p))
	}
	if len(fed.Operators) == 0 {
		root.addf("", "at least one [[operators]] entry is required, otherwise nobody can deploy or decrypt anything")
	}

	fed.Commons = Owner{Kind: KindCommons, Name: fed.Name, File: file, Domain: fed.Domain}
	if c := root.child("commons"); c != nil {
		readOwner(c, &fed.Commons, fed.Name)
		c.done()
	}

	if ns := root.child("nodes"); ns != nil {
		for _, name := range ns.keys() {
			t := ns.child(name)
			if t == nil {
				continue
			}
			n := &Node{Name: name, Owner: &fed.Commons, File: file, Line: t.line("")}
			n.Machine = t.str("machine", name)
			n.Capacity = t.integer("capacity", 0)
			readNode(t, n)
			fed.Nodes = append(fed.Nodes, n)
			t.done()
		}
		ns.done()
	}

	if ps := root.child("peers"); ps != nil {
		ps.addf("", "[peers] were V0.2 nodes that cosigned logs; pol V0.3 cities meet over the Zu protocol, remove the table")
	}
	root.done()
	return fed
}

// readNode reads the keys a shared [nodes.<name>] and a dedicated [node]
// have in common, and points V0.2's keys to where they went.
func readNode(t *obj, n *Node) {
	n.Region = t.str("region", "")
	gone(t, "domain", "a pol V0.3 node has no door of its own: every city answers on its own domain, remove it")
	gone(t, "home", "a pol V0.3 host runs one city, so every city is its node's home; remove it")
	gone(t, "log_origin", "pol V0.3 keeps no node log, remove it")
	gone(t, "ai", "set services = [\"ai\"] on the city instead; its key is asked by clan vars")
	gone(t, "stt", "set services = [\"stt\"] on the city instead; its key is asked by clan vars")
	gone(t, "keys", "API keys are per city now: list the city's services, clan vars asks for their keys")
	gone(t, "pages", "pol V0.3 has no code sites origin, remove it")
	gone(t, "env", "serve.py's SIBIAN_* settings are gone; pol is configured by its layer, which cclan writes")
	gone(t, "import", "V0.2 hub-data cannot be imported by cclan; pol's upgrade row reads V0.2 data, see docs/walkthrough.md")
}

// gone reports a key that an earlier spec version had, with where it went.
func gone(t *obj, key, why string) {
	if t.has(key) {
		t.get(key)
		t.addf(key, "%s: %s", t.name(key), why)
	}
}

func parseCity(file string, data []byte, fed *Federation, probs *Problems) *City {
	doc, err := toml.Parse(file, data)
	if err != nil {
		addParseError(probs, file, err)
		return nil
	}
	r := &reader{doc: doc, probs: probs}
	root := r.root()
	checkVersion(root)

	city := &City{}
	c := root.child("city")
	if c == nil {
		root.addf("", "missing [city] table")
		c = r.empty("city")
	}
	base := strings.TrimSuffix(filepath.Base(file), ".toml")
	city.Name = c.str("name", base)
	if city.Name != base {
		c.addf("name", "city.name (%s) must match the file name (%s.toml)", city.Name, base)
	}
	switch {
	case !ValidSub(city.Name):
		c.addf("name", "city name (%s) must be 3 to 30 lowercase letters, digits and single dashes, like a zuzalu.ink subdomain", city.Name)
	case reservedNames[city.Name] || (fed != nil && city.Name == fed.Name):
		c.addf("name", "city name (%s) is reserved", city.Name)
	}
	city.Display = c.str("display", city.Name)
	city.About = c.str("about", "")
	city.Lang = c.str("lang", "en")
	if !reLocale.MatchString(city.Lang) {
		c.addf("lang", "city.lang (%s) is not a language tag", city.Lang)
	}
	defDomain := ""
	if fed != nil && fed.Domain != "" {
		defDomain = city.Name + "." + fed.Domain
	}
	city.Domain = c.str("domain", defDomain)
	if city.Domain != "" && !ValidDomain(city.Domain) {
		c.addf("domain", "city.domain (%s) is not a valid domain", city.Domain)
	}
	city.Aliases = c.strList("aliases", nil)
	for _, a := range city.Aliases {
		if !ValidDomain(a) {
			c.addf("aliases", "city.aliases: (%s) is not a valid domain", a)
		}
	}
	city.Owner.Domain = city.Domain
	city.Kind = c.str("kind", CityPermanent)
	if city.Kind != CityPermanent && city.Kind != CityPopup {
		c.addf("kind", "city.kind (%s) must be permanent or popup", city.Kind)
	}
	city.Status = c.str("status", StatusActive)
	if city.Status != StatusActive && city.Status != StatusArchived {
		c.addf("status", "city.status (%s) must be active or archived", city.Status)
	}
	city.Timezone = c.str("timezone", "UTC")
	if _, err := time.LoadLocation(city.Timezone); err != nil {
		c.addf("timezone", "city.timezone (%s) is not an IANA time zone", city.Timezone)
	}
	city.Location = c.str("location", "")

	gone(c, "founders", "V0.2 founders became coordinators: list their did:zu (or did:web) as city.coordinators")
	gone(c, "id", "a V0.2 city number; pol V0.3 cities have a DID, which `cclan city found` records as city.did")
	city.Coordinators = c.strList("coordinators", nil)
	for _, d := range city.Coordinators {
		if !ValidDID(d) {
			c.addf("coordinators", "city.coordinators: (%s) is not a did:zu or did:web, the identity shown under Settings › Identity", d)
		}
	}
	city.DID = c.str("did", "")
	if city.DID != "" && !ValidDID(city.DID) {
		c.addf("did", "city.did (%s) is not a DID, `cclan city found %s` records it", city.DID, city.Name)
	}
	city.Admit = c.str("admit", AdmitManual)
	if city.Admit != AdmitManual && city.Admit != AdmitOpen {
		c.addf("admit", "city.admit (%s) must be manual (coordinators admit) or open (everyone who asks)", city.Admit)
	}
	city.Handles = c.boolean("handles", false)

	city.Plan = c.str("plan", "")
	city.Apps = c.strList("apps", nil)
	switch {
	case city.Plan == "" && city.Apps == nil:
		city.Plan = DefaultPlan
		city.Apps = append([]string{}, Presets[DefaultPlan]...)
	case city.Apps == nil:
		if p, ok := Presets[city.Plan]; ok {
			city.Apps = append([]string{}, p...)
		} else {
			c.addf("plan", "city.plan (%s) is not a preset (gathering, village, minimal); list the apps instead", city.Plan)
		}
	case city.Plan == "":
		city.Plan = PlanOf(city.Apps)
	}
	seen := map[string]bool{}
	for _, a := range city.Apps {
		e, ok := CatalogEntry(a)
		switch {
		case !ok:
			c.addf("apps", "city.apps: (%s) is not an app of the catalog", a)
		case e.Status == AppBase:
			c.addf("apps", "city.apps: (%s) comes with every city, leave it out", a)
		case e.Status == AppPlanned:
			c.addf("apps", "city.apps: (%s) is planned and cannot be chosen yet", a)
		case seen[a]:
			c.addf("apps", "city.apps: (%s) appears twice", a)
		}
		seen[a] = true
	}
	city.Apps = SortApps(city.Apps)
	if c.has("services") {
		city.Services = c.strList("services", nil)
	} else {
		city.Services = DefaultServices(city.Apps)
	}
	seenSvc := map[string]bool{}
	for _, sv := range city.Services {
		switch _, ok := ServiceEntry(sv); {
		case sv == "near":
			c.addf("services", "city.services: near is always on, leave it out")
		case !ok:
			c.addf("services", "city.services: (%s) is not a host service (%s)", sv, serviceIDs())
		case seenSvc[sv]:
			c.addf("services", "city.services: (%s) appears twice", sv)
		}
		seenSvc[sv] = true
	}
	city.OrderID = c.str("order", "")
	city.Contact = c.str("contact", "")
	city.Note = c.str("note", "")

	city.Lines = Lines{
		"city": c.line(""), "name": c.line("name"), "domain": c.line("domain"), "aliases": c.line("aliases"),
		"window": c.line("window"), "coordinators": c.line("coordinators"), "did": c.line("did"),
		"services": c.line("services"), "handles": c.line("handles"),
		"plan": c.line("plan"), "apps": c.line("plan"),
	}
	if c.has("apps") {
		city.Lines["apps"] = c.line("apps")
	}
	if w := c.child("window"); w != nil {
		if s := w.str("opens", ""); s != "" {
			d, err := ParseDate(s)
			if err != nil {
				w.addf("opens", "window.opens: %v", err)
			}
			city.Opens = d
		}
		if s := w.str("closes", ""); s != "" {
			d, err := ParseDate(s)
			if err != nil {
				w.addf("closes", "window.closes: %v", err)
			}
			city.Closes = d
		}
		switch {
		case city.Kind != CityPopup:
			w.addf("", "only popup cities have a window, set kind = \"popup\" or remove [city.window]")
		case city.Opens == nil || city.Closes == nil:
			w.addf("", "a popup city needs both window.opens and window.closes")
		case city.Closes.Before(city.Opens.Time):
			w.addf("closes", "window.closes (%s) is before window.opens (%s)", city.Closes, city.Opens)
		}
		w.done()
	} else if city.Kind == CityPopup {
		c.addf("kind", "a popup city needs [city.window] with opens and closes")
	}
	c.done()

	h := root.child("hosting")
	if h == nil {
		h = r.empty("hosting")
	}
	city.Lines["hosting"] = h.line("")
	city.Hosting = h.str("mode", HostShared)
	city.NodeName = h.str("node", "")
	city.Region = h.str("region", "")
	city.Port = h.integer("port", DefaultPort(city.Name))
	city.Lines["port"] = h.line("port")
	switch city.Hosting {
	case HostShared:
	case HostDedicated:
		if city.NodeName != "" {
			h.addf("node", "hosting.node names a shared node; a dedicated city runs its own [node] on its own machine")
		}
	default:
		h.addf("mode", "hosting.mode (%s) must be shared or dedicated", city.Hosting)
	}
	h.done()

	city.Owner.Kind = KindCity
	city.Owner.Name = city.Name
	city.Owner.File = file
	for _, p := range root.children("stewards") {
		city.Stewards = append(city.Stewards, readPerson(p))
	}
	readOwner(root, &city.Owner, city.Name)

	nt := root.child("node")
	if city.Hosting == HostDedicated {
		if nt == nil {
			nt = r.empty("node")
		}
		def := ""
		if len(city.Machines) == 1 {
			def = city.Machines[0].Name
		}
		n := &Node{Name: city.Name, City: city, Owner: &city.Owner, File: file, Line: nt.line("")}
		n.Machine = nt.str("machine", def)
		readNode(nt, n)
		if n.Region == "" {
			n.Region = city.Region
		}
		city.Node = n
		city.Lines["node"] = nt.line("")
		nt.done()
	} else if nt != nil {
		nt.addf("", "[node] is for dedicated cities; a shared city lives on hosting.node")
		nt.done()
	}
	root.done()
	return city
}

func checkVersion(root *obj) {
	switch v := root.integer("version", Version); v {
	case Version:
	case 1:
		root.addf("version", "spec version 1 described AT Protocol PDS cities; version 3 deploys pol V0.3 cities, see docs/spec.md to migrate")
	case 2:
		root.addf("version", "spec version 2 deployed V0.2 (sibian-os) nodes; version 3 deploys pol V0.3 cities, see docs/spec.md \"From version 2\" to migrate")
	default:
		root.addf("version", "spec version %d is not supported by this cclan (wants %d)", v, Version)
	}
}

func addParseError(probs *Problems, file string, err error) {
	var te *toml.Error
	if errors.As(err, &te) {
		probs.add(te.File, te.Line, "%s", te.Msg)
		return
	}
	probs.add(file, 0, "%v", err)
}

func readPerson(p *obj) Person {
	person := Person{
		Name:  p.str("name", ""),
		SSH:   p.str("ssh", ""),
		Age:   p.str("age", ""),
		Email: p.str("email", ""),
		Line:  p.line(""),
	}
	p.done()
	return person
}

// readOwner reads [machines.*] and [blocks.*] from t into o.
func readOwner(t *obj, o *Owner, prefix string) {
	if ms := t.child("machines"); ms != nil {
		for _, name := range ms.keys() {
			mt := ms.child(name)
			if mt == nil {
				continue
			}
			m := &Machine{
				Name:      name,
				ID:        prefix + "-" + name,
				Host:      mt.str("host", ""),
				IPv6:      mt.str("ipv6", ""),
				User:      mt.str("user", "root"),
				Port:      mt.integer("port", 22),
				System:    mt.str("system", "x86_64-linux"),
				Provider:  mt.str("provider", ""),
				Region:    mt.str("region", ""),
				Disk:      mt.str("disk", ""),
				BuildHost: mt.str("build_host", ""),
				Tags:      mt.strList("tags", nil),
				Line:      mt.line(""),
			}
			o.Machines = append(o.Machines, m)
			mt.done()
		}
		ms.done()
	}
	b := t.child("blocks")
	if b == nil {
		return
	}
	defaultMachine := ""
	if len(o.Machines) == 1 {
		defaultMachine = o.Machines[0].Name
	}
	city := o.Kind == KindCity

	if x := b.child("portal"); x != nil {
		if city {
			x.addf("", "a city's front door is its pol host; the portal is the federation's order site, declare it under [commons.blocks.portal]")
		}
		o.Blocks.Portal = &Portal{
			Machine:  x.str("machine", defaultMachine),
			Hostname: x.str("hostname", o.Domain),
			Root:     x.str("root", ""),
			Redirect: x.str("redirect", ""),
			API:      x.str("api", ""),
			Line:     x.line(""),
		}
		x.done()
	}
	for _, old := range []string{"pds", "plc"} {
		if x := b.child(old); x != nil {
			x.addf("", "blocks.%s is gone since spec version 2: cities run pol, see docs/spec.md", old)
			x.done()
		}
	}
	if x := b.child("backup"); x != nil {
		bk := &Backup{
			Enable:  x.boolean("enable", true),
			StartAt: x.str("start_at", "*-*-* 03:00:00"),
			Line:    x.line(""),
		}
		if city {
			if x.has("machine") {
				x.addf("machine", "cities do not host the vault; backups go to the commons vault")
			}
		} else {
			bk.Machine = x.str("machine", defaultMachine)
		}
		o.Blocks.Backup = bk
		x.done()
	}
	if x := b.child("monitoring"); x != nil {
		if city {
			x.addf("", "monitoring is a federation service, declare it under [commons.blocks.monitoring]")
		}
		o.Blocks.Monitoring = &Monitoring{
			Machine: x.str("machine", defaultMachine),
			Grafana: x.boolean("grafana", true),
			Line:    x.line(""),
		}
		x.done()
	}
	if x := b.child("mesh"); x != nil {
		if city {
			x.addf("", "the mesh is a federation service, declare it under [commons.blocks.mesh]")
		}
		var hosts []string
		for _, m := range o.Machines {
			if m.Host != "" {
				hosts = append(hosts, m.Name)
			}
		}
		o.Blocks.Mesh = &Mesh{
			Controllers: x.strList("controllers", hosts),
			Port:        x.integer("port", 51820),
			Line:        x.line(""),
		}
		x.done()
	}
	if apps := b.child("app"); apps != nil {
		for _, name := range apps.keys() {
			x := apps.child(name)
			if x == nil {
				continue
			}
			o.Blocks.Apps = append(o.Blocks.Apps, &App{
				Name:     name,
				Machine:  x.str("machine", defaultMachine),
				Image:    x.str("image", ""),
				Port:     x.integer("port", 0),
				Hostname: x.str("hostname", ""),
				Health:   x.str("health", "/"),
				Env:      x.strMap("env"),
				Secrets:  x.strList("secrets", nil),
				Prompts:  x.strList("prompts", nil),
				Volumes:  x.strList("volumes", nil),
				Postgres: x.boolean("postgres", false),
				PGScheme: x.str("postgres_scheme", "postgresql"),
				Cmd:      x.strList("cmd", nil),
				Line:     x.line(""),
			})
			x.done()
		}
		apps.done()
	}
	b.done()
}

// reader walks a decoded document, recording problems with their lines and
// noticing keys nobody asked for.
type reader struct {
	doc   *toml.Doc
	probs *Problems
}

func (r *reader) root() *obj { return &obj{r: r, m: r.doc.Root, used: map[string]bool{}} }

// empty stands in for a missing optional table so defaults still apply.
func (r *reader) empty(name string) *obj {
	return &obj{r: r, path: []string{name}, m: map[string]any{}, used: map[string]bool{}}
}

type obj struct {
	r    *reader
	path []string
	m    map[string]any
	used map[string]bool
}

func (o *obj) name(key string) string {
	parts := append(append([]string{}, o.path...), key)
	var out []string
	for _, p := range parts {
		if p == "" {
			continue
		}
		if isIndex(p) && len(out) > 0 {
			out[len(out)-1] += "[" + p + "]"
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, ".")
}

func isIndex(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func (o *obj) line(key string) int {
	if key == "" {
		return o.r.doc.Line(o.path...)
	}
	if l := o.r.doc.Line(append(append([]string{}, o.path...), key)...); l > 0 {
		return l
	}
	return o.r.doc.Line(o.path...)
}

func (o *obj) addf(key, format string, a ...any) {
	o.r.probs.add(o.r.doc.File, o.line(key), format, a...)
}

func (o *obj) has(key string) bool {
	_, ok := o.m[key]
	return ok
}

func (o *obj) get(key string) (any, bool) {
	o.used[key] = true
	v, ok := o.m[key]
	return v, ok
}

func (o *obj) str(key, def string) string {
	v, ok := o.get(key)
	if !ok {
		return def
	}
	s, ok := v.(string)
	if !ok {
		o.addf(key, "%s must be a string", o.name(key))
		return def
	}
	return strings.TrimSpace(s)
}

func (o *obj) strList(key string, def []string) []string {
	v, ok := o.get(key)
	if !ok {
		return def
	}
	arr, ok := v.([]any)
	if !ok {
		o.addf(key, "%s must be a list of strings", o.name(key))
		return def
	}
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		s, ok := x.(string)
		if !ok {
			o.addf(key, "%s must be a list of strings", o.name(key))
			return def
		}
		out = append(out, strings.TrimSpace(s))
	}
	return out
}

func (o *obj) integer(key string, def int) int {
	v, ok := o.get(key)
	if !ok {
		return def
	}
	n, ok := v.(int64)
	if !ok {
		o.addf(key, "%s must be an integer", o.name(key))
		return def
	}
	return int(n)
}

func (o *obj) boolean(key string, def bool) bool {
	v, ok := o.get(key)
	if !ok {
		return def
	}
	b, ok := v.(bool)
	if !ok {
		o.addf(key, "%s must be true or false", o.name(key))
		return def
	}
	return b
}

func (o *obj) child(key string) *obj {
	v, ok := o.get(key)
	if !ok {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		o.addf(key, "%s must be a table", o.name(key))
		return nil
	}
	return &obj{r: o.r, path: append(append([]string{}, o.path...), key), m: m, used: map[string]bool{}}
}

func (o *obj) children(key string) []*obj {
	v, ok := o.get(key)
	if !ok {
		return nil
	}
	arr, ok := v.([]any)
	if !ok {
		o.addf(key, "%s must be an array of tables, write [[%s]]", o.name(key), o.name(key))
		return nil
	}
	var out []*obj
	for i, x := range arr {
		m, ok := x.(map[string]any)
		if !ok {
			o.addf(key, "%s must be an array of tables, write [[%s]]", o.name(key), o.name(key))
			return nil
		}
		p := append(append([]string{}, o.path...), key, fmt.Sprint(i))
		out = append(out, &obj{r: o.r, path: p, m: m, used: map[string]bool{}})
	}
	return out
}

func (o *obj) strMap(key string) map[string]string {
	c := o.child(key)
	if c == nil {
		return nil
	}
	out := map[string]string{}
	for _, k := range c.keys() {
		out[k] = c.str(k, "")
	}
	c.done()
	return out
}

func (o *obj) keys() []string { return sortedKeys(o.m) }

// done reports keys that were never read, suggesting the closest known key.
func (o *obj) done() {
	for _, k := range o.keys() {
		if o.used[k] {
			continue
		}
		msg := fmt.Sprintf("unknown key %s", o.name(k))
		if s := closest(k, o.used); s != "" {
			msg += fmt.Sprintf(", did you mean %s?", o.name(s))
		}
		o.r.probs.add(o.r.doc.File, o.line(k), "%s", msg)
	}
}

func closest(k string, known map[string]bool) string {
	best, bestD := "", 3
	for _, c := range sortedKeys(known) {
		if d := distance(k, c); d < bestD {
			best, bestD = c, d
		}
	}
	return best
}

// distance is the Levenshtein distance between a and b.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
