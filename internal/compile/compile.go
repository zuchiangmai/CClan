// Package compile turns a CClan repo into clan-native artifacts:
//
//	cclan/clan.json      a clan module: meta, vars recipients, inventory
//	cclan/registry.json  the federation directory zuzalu.ink and nodes read
//	cclan/dns.txt        the public records the federation needs
//
// Output is deterministic and contains nothing time-dependent, so `git diff`
// after `cclan gen --write` is an exact plan of what clan will do. Besides
// the specs, the compiler reads one thing clan itself keeps in the repo:
// inventory.json (which machines are installed, so the registry can tell an
// order's stage).
//
// Every city becomes one entry of the @cclan/pol instance on the machine of
// its node, carrying the pol layer its host starts with (the same JSON
// patch format as pol's deploy/zuchiangmai.com/layer.json). Secrets never
// pass through here: API keys are clan vars prompts and the city's keys are
// made by the host itself on first start, in its state directory.
package compile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/zuchiangmai/cclan/internal/spec"
)

// Paths of the generated files, relative to the repo root.
const (
	Dir          = "cclan"
	ClanFile     = "cclan/clan.json"
	RegistryFile = "cclan/registry.json"
	DNSFile      = "cclan/dns.txt"
)

// Input is the flake input that provides the @cclan/* services.
const Input = "cclan"

// Tags every CClan machine carries. City tags carry per-city settings, so
// they are reserved: specs cannot set them by hand.
const (
	TagAll     = "cclan"
	TagCommons = "cclan-commons"
	TagCity    = "cclan-city"
	TagNode    = "cclan-node"
)

// CityTag is the tag of every machine of a city.
func CityTag(city string) string { return "city-" + city }

// Artifacts are the compiled outputs.
type Artifacts struct {
	Clan     map[string]any
	Registry *Registry
	DNS      []Record
	// Instances maps every generated instance name to the owner that caused it.
	Instances map[string]string
}

// Files renders the artifacts to bytes, keyed by repo-relative path.
func (a *Artifacts) Files() (map[string][]byte, error) {
	clan, err := marshal(a.Clan)
	if err != nil {
		return nil, err
	}
	reg, err := marshal(a.Registry)
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		ClanFile:     clan,
		RegistryFile: reg,
		DNSFile:      []byte(RenderDNS(a.DNS)),
	}, nil
}

func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// obj is shorthand for a JSON object.
type obj = map[string]any

// Compile builds the artifacts for a validated repo.
func Compile(repo *spec.Repo) (*Artifacts, error) {
	c := &compiler{repo: repo, fed: repo.Federation, instances: obj{}, owners: map[string]string{}}
	if err := c.run(); err != nil {
		return nil, err
	}
	return &Artifacts{
		Clan: obj{
			"meta":      c.meta(),
			"vars":      c.vars(),
			"inventory": obj{"machines": c.machines(), "instances": c.instances},
		},
		Registry:  BuildRegistry(repo),
		DNS:       BuildDNS(repo),
		Instances: c.owners,
	}, nil
}

type compiler struct {
	repo      *spec.Repo
	fed       *spec.Federation
	instances obj
	owners    map[string]string
}

// deployed returns the commons and every active city, as owners.
func (c *compiler) deployed() []*spec.Owner {
	out := []*spec.Owner{&c.fed.Commons}
	for _, city := range c.repo.Active() {
		out = append(out, &city.Owner)
	}
	return out
}

func (c *compiler) allMachines() []*spec.Machine {
	var out []*spec.Machine
	for _, o := range c.deployed() {
		out = append(out, o.Machines...)
	}
	return out
}

func (c *compiler) add(name, owner string, inst obj) error {
	if prev, ok := c.owners[name]; ok {
		return fmt.Errorf("instance name %s is produced by both (%s) and (%s), rename a block or a city", name, prev, owner)
	}
	c.owners[name] = owner
	c.instances[name] = inst
	return nil
}

func (c *compiler) meta() obj {
	m := obj{"name": c.fed.Name, "domain": c.fed.InfraDomain}
	if c.fed.Summary != "" {
		m["description"] = c.fed.Summary
	}
	return m
}

// vars scopes secrets: operators can decrypt everything, a city's stewards
// can decrypt the keys of their own city's machines and nothing else.
func (c *compiler) vars() obj {
	settings := obj{"secretStore": c.fed.Secrets.Store}
	if c.fed.Secrets.Store != "age" {
		return obj{"settings": settings}
	}
	ops := recipients(c.fed.Operators)
	hosts := obj{}
	for _, city := range c.repo.Active() {
		if len(city.Stewards) == 0 {
			continue
		}
		r := recipients(append(append([]spec.Person{}, c.fed.Operators...), city.Stewards...))
		for _, m := range city.Machines {
			hosts[m.ID] = r
		}
	}
	rec := obj{"default": ops}
	if len(hosts) > 0 {
		rec["hosts"] = hosts
	}
	settings["recipients"] = rec
	return obj{"settings": settings}
}

func recipients(people []spec.Person) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range people {
		if r := p.Recipient(); r != "" && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	sort.Strings(out)
	return out
}

func (c *compiler) machines() obj {
	nodeOf := map[string]*spec.Node{}
	for _, n := range c.repo.Nodes() {
		if m := n.Host(); m != nil {
			nodeOf[m.ID] = n
		}
	}
	out := obj{}
	for _, o := range c.deployed() {
		for _, m := range o.Machines {
			tags := []string{TagAll}
			desc := ""
			if o.Kind == spec.KindCommons {
				tags = append(tags, TagCommons)
				desc = fmt.Sprintf("%s commons / %s", c.fed.Display, m.Name)
			} else {
				tags = append(tags, TagCity, CityTag(o.Name))
				desc = fmt.Sprintf("%s / %s", c.repo.City(o.Name).Display, m.Name)
			}
			if n := nodeOf[m.ID]; n != nil {
				tags = append(tags, TagNode)
				desc += fmt.Sprintf(" (pol node %s, %d cities)", n.Name, len(c.repo.CitiesOn(n)))
			}
			if m.Provider != "" {
				tags = append(tags, "provider-"+m.Provider)
			}
			if m.Region != "" {
				tags = append(tags, "region-"+m.Region)
			}
			tags = append(tags, m.Tags...)
			sort.Strings(tags)
			entry := obj{"description": desc, "tags": tags}
			deploy := obj{}
			if t := m.Target(); t != "" {
				deploy["targetHost"] = t
			}
			if m.BuildHost != "" {
				deploy["buildHost"] = m.BuildHost
			}
			if len(deploy) > 0 {
				entry["deploy"] = deploy
			}
			out[m.ID] = entry
		}
	}
	return out
}

func coreModule(name string) obj { return obj{"name": name} }
func cclanModule(name string) obj {
	return obj{"name": "@cclan/" + name, "input": Input}
}

func (c *compiler) run() error {
	all := c.allMachines()
	if len(all) == 0 {
		return nil
	}
	fedName := c.fed.Name
	everyone := obj{TagAll: obj{}}

	// Base: platform, time zone, state version, ACME account.
	base := obj{}
	for _, o := range c.deployed() {
		tz := "UTC"
		if o.Kind == spec.KindCity {
			tz = c.repo.City(o.Name).Timezone
		}
		for _, m := range o.Machines {
			base[m.ID] = obj{"settings": obj{"owner": o.Label(), "system": m.System, "timezone": tz}}
		}
	}
	if err := c.add("cclan-base", fedName, obj{
		"module": cclanModule("base"),
		"roles": obj{"default": obj{
			"tags":     everyone,
			"settings": obj{"federation": fedName, "acmeEmail": c.fed.ACMEEmail},
			"machines": base,
		}},
	}); err != nil {
		return err
	}

	// SSH: operators everywhere, stewards on their city via its tag.
	server := obj{
		"tags":     obj{TagAll: obj{}},
		"settings": obj{"authorizedKeys": keys("operator", c.fed.Operators)},
	}
	tags := server["tags"].(obj)
	for _, city := range c.repo.Active() {
		if len(city.Stewards) > 0 && len(city.Machines) > 0 {
			tags[CityTag(city.Name)] = obj{"settings": obj{"authorizedKeys": keys("steward", city.Stewards)}}
		}
	}
	if err := c.add("cclan-sshd", fedName, obj{
		"module": coreModule("sshd"),
		"roles":  obj{"server": server, "client": obj{"tags": everyone}},
	}); err != nil {
		return err
	}

	// A random root password per machine, readable with `clan vars get`.
	if err := c.add("cclan-root", fedName, obj{
		"module": coreModule("users"),
		"roles": obj{"default": obj{
			"tags":     everyone,
			"settings": obj{"user": "root", "prompt": false},
		}},
	}); err != nil {
		return err
	}

	// Reachability: public hosts directly, everything else through iroh.
	direct := obj{}
	for _, m := range all {
		if m.Host == "" {
			continue
		}
		s := obj{"host": m.Host}
		if m.Port != 22 {
			s["port"] = m.Port
		}
		if m.User != "root" {
			s["user"] = m.User
		}
		direct[m.ID] = obj{"settings": s}
	}
	if len(direct) > 0 {
		if err := c.add("cclan-internet", fedName, obj{
			"module": coreModule("internet"),
			"roles":  obj{"default": obj{"machines": direct}},
		}); err != nil {
			return err
		}
	}
	if err := c.add("cclan-iroh", fedName, obj{
		"module": coreModule("p2p-ssh-iroh"),
		"roles":  obj{"server": obj{"tags": everyone}},
	}); err != nil {
		return err
	}

	if err := c.commonsInfra(all); err != nil {
		return err
	}
	if err := c.nodes(); err != nil {
		return err
	}
	for _, o := range c.deployed() {
		if err := c.blocks(o); err != nil {
			return err
		}
	}
	return nil
}

func keys(prefix string, people []spec.Person) obj {
	out := obj{}
	for _, p := range people {
		out[prefix+"-"+p.Name] = p.SSH
	}
	return out
}

// commonsInfra wires the federation-wide services that span cities.
func (c *compiler) commonsInfra(all []*spec.Machine) error {
	commons := &c.fed.Commons
	fedName := c.fed.Name
	b := commons.Blocks

	meshName := "cclan-mesh"
	if mesh := b.Mesh; mesh != nil {
		controllers := obj{}
		isController := map[string]bool{}
		for _, name := range mesh.Controllers {
			m := commons.Machine(name)
			isController[m.ID] = true
			s := obj{"endpoint": m.Host}
			if mesh.Port != 51820 {
				s["port"] = mesh.Port
			}
			controllers[m.ID] = obj{"settings": s}
		}
		peers := obj{}
		first := commons.Machine(mesh.Controllers[0]).ID
		for _, m := range all {
			if isController[m.ID] {
				continue
			}
			if len(mesh.Controllers) > 1 {
				peers[m.ID] = obj{"settings": obj{"controller": first}}
			} else {
				peers[m.ID] = obj{}
			}
		}
		roles := obj{"controller": obj{"machines": controllers}}
		if len(peers) > 0 {
			roles["peer"] = obj{"machines": peers}
		}
		if err := c.add(meshName, fedName, obj{"module": coreModule("wireguard"), "roles": roles}); err != nil {
			return err
		}
	}

	if bk := b.Backup; bk != nil && bk.Enable {
		vault := commons.Machine(bk.Machine)
		address := vault.Host
		if b.Mesh != nil {
			address = vault.ID + "." + meshName
		}
		serverSettings := obj{}
		if address != "" {
			serverSettings["address"] = address
		}
		clients := obj{}
		for _, o := range c.deployed() {
			start := bk.StartAt
			if o.Kind == spec.KindCity {
				if cb := o.Blocks.Backup; cb != nil {
					if !cb.Enable {
						continue
					}
					start = cb.StartAt
				}
			}
			for _, m := range o.Machines {
				if m.ID == vault.ID {
					continue
				}
				clients[m.ID] = obj{"settings": obj{"startAt": start}}
			}
		}
		roles := obj{"server": obj{"machines": obj{vault.ID: obj{"settings": serverSettings}}}}
		if len(clients) > 0 {
			roles["client"] = obj{"machines": clients}
		}
		if err := c.add("cclan-backup", fedName, obj{"module": coreModule("borgbackup"), "roles": roles}); err != nil {
			return err
		}
	}

	if mon := b.Monitoring; mon != nil {
		server := commons.Machine(mon.Machine)
		if err := c.add("cclan-monitoring", fedName, obj{
			"module": coreModule("monitoring"),
			"roles": obj{
				"server": obj{"machines": obj{server.ID: obj{"settings": obj{"grafana": obj{"enable": mon.Grafana}}}}},
				// Caddy fronts the server's nginx and redirects plain HTTP,
				// so clients push over HTTPS.
				"client": obj{"tags": obj{TagAll: obj{}}, "settings": obj{"useSSL": true}},
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

// nodes compiles every city into one @cclan/pol instance: per machine, the
// pol hosts it runs, each with the layer it starts with, its port and relay
// port, the domains Caddy serves for it and the names of the API keys clan
// vars asks for.
func (c *compiler) nodes() error {
	machines := obj{}
	for _, n := range c.repo.Nodes() {
		m := n.Host()
		cities := c.repo.CitiesOn(n)
		if m == nil || len(cities) == 0 {
			continue
		}
		var entries []any
		for _, city := range cities {
			e := obj{
				"name":      city.Name,
				"domain":    city.Domain,
				"hosts":     city.Hosts(),
				"port":      city.Port,
				"relayPort": city.RelayPort(),
				"handles":   city.Handles,
				"keys":      sorted(spec.ServiceKeys(city.Services)),
				"layer":     Layer(c.fed, city),
			}
			entries = append(entries, e)
		}
		s := obj{
			"input":     c.fed.Pol.Input,
			"directory": c.fed.Pol.Directory,
			"cities":    entries,
		}
		if c.fed.Pol.NpmHash != "" {
			s["npmDepsHash"] = c.fed.Pol.NpmHash
		}
		machines[m.ID] = obj{"settings": s}
	}
	if len(machines) == 0 {
		return nil
	}
	return c.add("cclan-pol", c.fed.Name, obj{
		"module": cclanModule("pol"),
		"roles":  obj{"node": obj{"machines": machines}},
	})
}

// Layer is the pol layer a city's host starts with: `--profile host
// --patch <layer>`, rows as in pol's packages/bundle-host. The data
// directory and key file are the city's own; until `cclan city found`
// records the city's DID the host may make one (cities.create), after that
// a missing key file is an error, never a second city.
func Layer(fed *spec.Federation, city *spec.City) obj {
	site := city.URL()
	data := city.DataDir()
	origins := []string{}
	for _, h := range city.Hosts() {
		origins = append(origins, "https://"+h)
	}
	cities := obj{
		"keyFile":  data + "/city.json",
		"create":   !city.Founded(),
		"endpoint": site,
		"handle":   city.Domain,
		"admit":    city.Admit,
		"name":     city.Display,
		"appoint":  sorted(city.Coordinators),
	}
	patches := []any{
		obj{"op": "config", "id": "http", "config": obj{"port": city.Port, "hostname": "127.0.0.1", "origins": origins}},
		obj{"op": "config", "id": "did", "config": obj{"data": data, "directory": fed.Pol.Directory, "dev": false}},
		obj{"op": "config", "id": "records", "config": obj{"data": data}},
		obj{"op": "config", "id": "auth", "config": obj{"loginPage": site + "/login"}},
		obj{"op": "config", "id": "cities", "config": cities},
		obj{"op": "disabled", "id": "near", "disabled": false},
	}
	for _, sv := range city.Services {
		patches = append(patches, obj{"op": "disabled", "id": sv, "disabled": false})
	}
	garden := obj{"domain": ""}
	if city.Handles {
		garden["domain"] = city.Domain
	}
	patches = append(patches, obj{"op": "config", "id": "garden", "config": garden})
	return obj{"source": "cclan:" + city.Name, "patches": patches}
}

// blocks compiles one owner's portal and apps into service instances.
func (c *compiler) blocks(o *spec.Owner) error {
	id := func(machine string) string { return o.Machine(machine).ID }
	inst := func(block string) string { return o.Name + "-" + block }
	label := o.Label()
	b := o.Blocks

	if p := b.Portal; p != nil {
		s := obj{"hostname": p.Hostname, "registry": toJSONValue(BuildRegistry(c.repo))}
		switch {
		case p.Redirect != "":
			s["redirect"] = p.Redirect
		case p.Root != "":
			s["root"] = p.Root
		default:
			s["page"] = c.page()
		}
		if p.API != "" {
			for _, a := range b.Apps {
				if a.Name == p.API {
					s["api"] = a.Port
				}
			}
		}
		if err := c.add(inst("portal"), label, obj{
			"module": cclanModule("portal"),
			"roles":  obj{"default": obj{"machines": obj{id(p.Machine): obj{"settings": s}}}},
		}); err != nil {
			return err
		}
	}
	for _, a := range b.Apps {
		s := obj{"image": a.Image}
		if a.Port != 0 {
			s["port"] = a.Port
		}
		if a.Hostname != "" {
			s["hostname"] = a.Hostname
		}
		if len(a.Env) > 0 {
			s["env"] = a.Env
		}
		if len(a.Secrets) > 0 {
			s["secrets"] = a.Secrets
		}
		if len(a.Prompts) > 0 {
			s["prompts"] = a.Prompts
		}
		if len(a.Volumes) > 0 {
			s["volumes"] = a.Volumes
		}
		if a.Postgres {
			s["postgres"] = true
			s["postgresScheme"] = a.PGScheme
		}
		if len(a.Cmd) > 0 {
			s["cmd"] = a.Cmd
		}
		if err := c.add(inst(a.Name), label, obj{
			"module": cclanModule("app"),
			"roles":  obj{"default": obj{"machines": obj{id(a.Machine): obj{"settings": s}}}},
		}); err != nil {
			return err
		}
	}
	return nil
}

// page is what a portal without root or redirect renders: the directory
// of cities, with a link to each one that is live.
func (c *compiler) page() obj {
	var cities []any
	for _, city := range c.repo.Cities {
		entry := obj{"name": city.Name, "display": city.Display, "domain": city.Domain, "kind": city.Kind, "status": city.Status}
		if city.About != "" {
			entry["about"] = city.About
		}
		if city.Opens != nil {
			entry["window"] = city.Opens.String() + " to " + city.Closes.String()
		}
		if city.Status == spec.StatusActive && city.Founded() {
			entry["url"] = city.URL()
		}
		cities = append(cities, entry)
	}
	return obj{"title": c.fed.Display, "summary": c.fed.Summary, "cities": orEmpty(cities)}
}

// Installed reports whether clan has installed the machine: clan records
// installedAt in inventory.json after `clan machines install`.
func Installed(root, id string) bool {
	data, err := os.ReadFile(filepath.Join(root, "inventory.json"))
	if err != nil {
		return false
	}
	var inv struct {
		Machines map[string]struct {
			InstalledAt *int64 `json:"installedAt"`
		} `json:"machines"`
	}
	if json.Unmarshal(data, &inv) != nil {
		return false
	}
	m, ok := inv.Machines[id]
	return ok && m.InstalledAt != nil
}

func keysOf[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sorted(s []string) []string {
	out := append([]string{}, s...)
	sort.Strings(out)
	if out == nil {
		return []string{}
	}
	return out
}

func orEmpty(s []any) []any {
	if s == nil {
		return []any{}
	}
	return s
}

// toJSONValue round-trips v through JSON so it embeds as plain data.
func toJSONValue(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}
