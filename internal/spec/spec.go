// Package spec is the CClan data model: one federation (cclan.toml) and any
// number of city-states (cities/<name>.toml).
//
// A city is what an organizer orders on zuzalu.ink: a name, a subdomain, a
// set of apps, a hosting choice and the identity that may found it. Cities
// live on sibian-os nodes (serve.py): a shared node hosts several cities,
// each on its own domain, and a dedicated node belongs to one city. Nodes run
// on machines, and machines belong to the commons or to a city.
//
// The model only describes intent. internal/compile turns it into clan-core
// inventory, and clan does every deployment step.
package spec

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Version is the spec format version this build understands.
const Version = 2

// Repo is a loaded federation repository.
type Repo struct {
	Root       string
	Federation *Federation
	Cities     []*City
}

// City returns the city with the given name.
func (r *Repo) City(name string) *City {
	for _, c := range r.Cities {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Owners returns the commons followed by every city, in name order.
func (r *Repo) Owners() []*Owner {
	out := []*Owner{&r.Federation.Commons}
	for _, c := range r.Cities {
		out = append(out, &c.Owner)
	}
	return out
}

// Active returns the cities that are deployed (everything but archived).
func (r *Repo) Active() []*City {
	var out []*City
	for _, c := range r.Cities {
		if c.Status != StatusArchived {
			out = append(out, c)
		}
	}
	return out
}

// Machine finds a machine by its clan machine name.
func (r *Repo) Machine(id string) (*Owner, *Machine) {
	for _, o := range r.Owners() {
		for _, m := range o.Machines {
			if m.ID == id {
				return o, m
			}
		}
	}
	return nil, nil
}

// Nodes returns every node that runs: the shared nodes of the commons, then
// the dedicated nodes of active cities, in name order.
func (r *Repo) Nodes() []*Node {
	out := append([]*Node{}, r.Federation.Nodes...)
	for _, c := range r.Active() {
		if c.Hosting == HostDedicated && c.Node != nil {
			out = append(out, c.Node)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Node returns the node with the given name: a shared node, or the city
// whose dedicated node it is.
func (r *Repo) Node(name string) *Node {
	for _, n := range r.Nodes() {
		if n.Name == name {
			return n
		}
	}
	return nil
}

// CitiesOn returns the active cities a node serves.
func (r *Repo) CitiesOn(n *Node) []*City {
	var out []*City
	for _, c := range r.Active() {
		if c.Node == n {
			out = append(out, c)
		}
	}
	return out
}

// Federation is the network the cities belong to and the commons it runs.
type Federation struct {
	File        string
	Name        string // clan meta.name
	Display     string
	Domain      string // the order site and the default parent of city domains
	InfraDomain string // clan meta.domain: <machine>.<infra_domain>
	Summary     string
	ACMEEmail   string
	Reserved    []string // names no city may take; also every node's reserved.txt
	Blocked     []string // identities whose gardens every node closes (blocked.txt)

	Sibian    Sibian
	Witness   Witness
	Secrets   Secrets
	Operators []Person
	Commons   Owner
	Nodes     []*Node // shared nodes, on commons machines
	Peers     []*Peer // sibian nodes outside this repository
	Lines     Lines
}

// Lines remembers where keys were written, for problems found after parsing.
type Lines map[string]int

// Sibian says where the sibian-os code comes from.
type Sibian struct {
	Input    string // flake input of the federation that holds the sibian-os checkout
	Checkout string // a local checkout, for `cclan status` (code) and `cclan audit`
	NpmHash  string // fetchNpmDeps hash of its package-lock.json
}

// Witness is the federation's transparency-log policy: every node cosigns
// every other node's checkpoints, and each node asks for Quorum of them.
type Witness struct {
	Quorum int
	Line   int
}

// Secrets selects the clan vars backend.
type Secrets struct {
	Store string // "age" or "sops"
}

// Person is an operator or a steward. The SSH key is the identity: it opens
// root SSH on the machines the person is responsible for and, unless an age
// key is given, it is also the age recipient for their secrets.
type Person struct {
	Name  string
	SSH   string
	Age   string
	Email string
	Line  int
}

// Recipient is the age recipient for the person.
func (p Person) Recipient() string {
	if p.Age != "" {
		return p.Age
	}
	return strings.TrimSpace(sshKeyNoComment(p.SSH))
}

// sshKeyNoComment strips the trailing comment of an OpenSSH public key.
func sshKeyNoComment(key string) string {
	f := strings.Fields(key)
	if len(f) >= 2 {
		return f[0] + " " + f[1]
	}
	return key
}

// OwnerKind tells the commons apart from cities.
type OwnerKind string

const (
	KindCommons OwnerKind = "commons"
	KindCity    OwnerKind = "city"
)

// Owner is anything that owns machines and blocks: the commons or a city.
type Owner struct {
	Kind     OwnerKind
	Name     string // city name, or the federation name for the commons
	File     string
	Domain   string
	Stewards []Person
	Machines []*Machine
	Blocks   Blocks
}

// Label is how the owner appears in output: the city name or "commons".
func (o *Owner) Label() string {
	if o.Kind == KindCommons {
		return "commons"
	}
	return o.Name
}

// Machine returns the owner's machine with the given local name.
func (o *Owner) Machine(name string) *Machine {
	for _, m := range o.Machines {
		if m.Name == name {
			return m
		}
	}
	return nil
}

// Machine is a server owned by a city or by the commons.
type Machine struct {
	Name      string // local name inside the owner
	ID        string // clan machine name, "<owner>-<name>"
	Host      string // public IP or DNS name; empty means reachable via iroh only
	IPv6      string
	User      string
	Port      int
	System    string
	Provider  string
	Region    string
	Disk      string // install target, e.g. /dev/disk/by-id/...
	BuildHost string
	Tags      []string
	Line      int
}

// Target is the ssh destination clan deploys to.
func (m *Machine) Target() string {
	if m.Host == "" {
		return ""
	}
	t := m.User + "@" + m.Host
	if m.Port != 0 && m.Port != 22 {
		t += fmt.Sprintf(":%d", m.Port)
	}
	return t
}

// Blocks are the services an owner runs besides its sibian node. The
// commons runs the portal (the order site with the registry), the backup
// vault, monitoring and the mesh; any owner may run container apps.
type Blocks struct {
	Portal     *Portal
	Backup     *Backup
	Monitoring *Monitoring
	Mesh       *Mesh
	Apps       []*App
}

// Portal is the federation's front door, e.g. zuzalu.ink: a static site
// (the order wizard) that also publishes the registry.
type Portal struct {
	Machine  string
	Hostname string // default: the federation domain
	Root     string // repo-relative directory with static files
	Redirect string // redirect every request to this URL instead
	API      string // proxy /api/* to this app block (the order backend)
	Line     int
}

// Backup is the borgbackup server (commons) or a city's backup preference.
type Backup struct {
	Enable  bool
	Machine string // commons only: the vault
	StartAt string // systemd calendar for clients
	Line    int
}

// Monitoring is the federation's metrics and logs server (commons only).
type Monitoring struct {
	Machine string
	Grafana bool
	Line    int
}

// Mesh is a WireGuard overlay with commons machines as controllers.
type Mesh struct {
	Controllers []string
	Port        int
	Line        int
}

// App is any OCI image a community already runs: an order backend, a bot.
type App struct {
	Name     string
	Machine  string
	Image    string
	Port     int // container port, published on 127.0.0.1:<port>
	Hostname string
	Health   string
	Env      map[string]string
	Secrets  []string // env vars whose random values clan vars generates
	Prompts  []string // env vars a steward types in once, kept encrypted by clan vars
	Volumes  []string // container paths persisted and backed up
	Postgres bool     // a local database, exported as DATABASE_URL
	PGScheme string   // URL scheme of DATABASE_URL, e.g. postgresql+psycopg
	Cmd      []string
	Line     int
}

// Node is one sibian-os server: serve.py with its hub-data directory, the
// iroh relay and a Caddy front. A shared node is declared in cclan.toml as
// [nodes.<name>] on a commons machine and serves several cities, each on
// its own domain, with the node's own domain as the door (base.txt). A
// dedicated node is a city's [node] table on the city's machine: the city's
// domain is the node's domain and, once founded, its home (home.txt).
type Node struct {
	Name     string // [nodes.<name>], or the city name for a dedicated node
	City     *City  // the city of a dedicated node; nil for a shared node
	Owner    *Owner // the commons, or the city
	Machine  string // the owner's machine that runs the node
	Domain   string // where the node answers; the log origin is derived from it
	Origin   string // transparency-log origin, fixed forever once the node starts
	Region   string // zuzalu.ink's data-center choice; orders for it land here
	Capacity int    // shared nodes: how many cities placement may put here
	Home     string // shared nodes: the city whose door the node's domain is
	AI       []string
	STT      []string
	Keys     []string // server-wide API keys asked once: deepseek, openrouter, soniox
	Pages    string   // https:// origin that serves people's code sites (pages.txt)
	Env      map[string]string
	Import   string // ssh destination of an existing node whose hub-data moves here
	File     string
	Line     int
}

// Shared reports whether the node hosts several cities.
func (n *Node) Shared() bool { return n.City == nil }

// Host returns the machine the node runs on.
func (n *Node) Host() *Machine {
	if n.Owner == nil {
		return nil
	}
	return n.Owner.Machine(n.Machine)
}

// URL is the node's own address.
func (n *Node) URL() string { return "https://" + n.Domain }

// LogName is the signed-note name of the node's log, "<origin>".
func (n *Node) LogName() string { return n.Origin }

// WitnessName is the signed-note name the node cosigns with, C2SP style:
// the host part of the origin followed by /witness (server/tlog.py).
func (n *Node) WitnessName() string {
	host, _, _ := strings.Cut(n.Origin, "/")
	return host + "/witness"
}

// Peer is a sibian node outside this repository, e.g. one that still runs
// on exe.dev. Every node of the federation witnesses it and lists it as a
// witness, so its operator only has to add the federation's nodes back.
type Peer struct {
	Name    string
	URL     string // https://...
	Log     string // log vkey, "<origin>+<id>+<key>" from /log/key
	Witness string // witness vkey from /log/key
	Line    int
}

// Origin is the peer's log origin, the name part of its log vkey.
func (p *Peer) Origin() string {
	name, _, _ := strings.Cut(p.Log, "+")
	return name
}

// City kinds, statuses and hosting modes.
const (
	CityPermanent  = "permanent"
	CityPopup      = "popup"
	StatusActive   = "active"
	StatusArchived = "archived"
	HostShared     = "shared"
	HostDedicated  = "dedicated"
)

// City is a city-state: a permanent community or a pop-up village. Its
// fields follow the zuzalu.ink order: community, apps, hosting, founder.
type City struct {
	Owner
	Display  string
	About    string
	Lang     string
	Kind     string
	Status   string
	Timezone string
	Location string
	Aliases  []string // more domains that open the city (Caddy serves them too)
	Opens    *Date
	Closes   *Date

	Founders []string // identity numbers (64 hex) allowed to found the city on its node
	ID       string   // city number of the founded city, recorded by `cclan city found`

	Plan    string   // zuzalu.ink preset: gathering, village, minimal, custom
	Apps    []string // optional apps chosen in the order
	OrderID string   // zuzalu.ink order id, so its progress page can find the city
	Contact string   // organizer's email or Telegram; private, never in the registry
	Note    string

	Hosting  string // shared or dedicated
	NodeName string // shared: the node in cclan.toml
	Region   string
	Node     *Node // resolved: the node that serves the city

	Lines Lines
}

// URL is the city's address.
func (c *City) URL() string { return "https://" + c.Domain }

// Hosts are every domain that opens the city.
func (c *City) Hosts() []string { return append([]string{c.Domain}, c.Aliases...) }

// Date is a calendar date (no time of day).
type Date struct{ time.Time }

// ParseDate reads YYYY-MM-DD.
func ParseDate(s string) (*Date, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil, fmt.Errorf("%q is not a date (YYYY-MM-DD)", s)
	}
	return &Date{t}, nil
}

func (d *Date) String() string {
	if d == nil {
		return ""
	}
	return d.Format("2006-01-02")
}

// sortedKeys returns the keys of m in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
