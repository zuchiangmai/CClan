// Package spec is the CClan data model: one federation (cclan.toml) and any
// number of city-states (cities/<name>.toml).
//
// A city is what an organizer orders on zuzalu.ink: a name, a domain, a set
// of apps, a hosting choice and the coordinators (did:zu or did:web) the city
// appoints when it starts. Every city is one pol V0.3 host process with its
// own city DID, data directory, port and iroh relay (pol runs one city per
// host). A node is a machine that runs such hosts: a shared node of the
// commons runs several cities side by side, a dedicated node belongs to one
// city. Machines belong to the commons or to a city.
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
const Version = 3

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
	Reserved    []string // names no city may take

	Pol       Pol
	Secrets   Secrets
	Operators []Person
	Commons   Owner
	Nodes     []*Node // shared nodes, on commons machines
	Lines     Lines
}

// Lines remembers where keys were written, for problems found after parsing.
type Lines map[string]int

// Pol says where the pol V0.3 code comes from and which did:zu directory
// the cities register with.
type Pol struct {
	Input     string // flake input of the federation that holds the pol checkout
	Checkout  string // a local checkout, for `cclan status` (code)
	NpmHash   string // fetchNpmDeps hash of its package-lock.json
	Directory string // did:zu directory (PLC fork), e.g. https://plc.zuzalu.ink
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

// Blocks are the services an owner runs besides its pol cities. The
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

// Node is a machine that runs pol hosts, one per city placed on it. A
// shared node is declared in cclan.toml as [nodes.<name>] on a commons
// machine and runs several cities, each with its own port, data directory
// and domain; zuzalu.ink orders for its region land there. A dedicated node
// is a city's [node] table on the city's own machine.
type Node struct {
	Name     string // [nodes.<name>], or the city name for a dedicated node
	City     *City  // the city of a dedicated node; nil for a shared node
	Owner    *Owner // the commons, or the city
	Machine  string // the owner's machine that runs the node
	Region   string // zuzalu.ink's data-center choice; orders for it land here
	Capacity int    // shared nodes: how many cities placement may put here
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

// City kinds, statuses and hosting modes.
const (
	CityPermanent  = "permanent"
	CityPopup      = "popup"
	StatusActive   = "active"
	StatusArchived = "archived"
	HostShared     = "shared"
	HostDedicated  = "dedicated"
	AdmitManual    = "manual"
	AdmitOpen      = "open"
)

// City is a city-state: a permanent community or a pop-up village. Its
// fields follow the zuzalu.ink order: community, apps, hosting, coordinators.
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

	Coordinators []string // did:zu or did:web the city appoints when it starts (pol cities.appoint)
	DID          string   // the city's own DID, recorded by `cclan city found` from /.well-known/pol-city
	Admit        string   // manual: coordinators admit joins; open: every join is admitted
	Handles      bool     // every resident name is also <name>.<domain> (pol garden.domain)
	Services     []string // host services the city turns on: ai, stt, art, link, geo, social, sola
	Port         int      // the pol host's port on 127.0.0.1; the iroh relay takes Port+RelayOffset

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

// RelayPort is where the city's iroh relay listens on 127.0.0.1.
func (c *City) RelayPort() int { return c.Port + RelayOffset }

// DataDir is the city's pol data directory on its machine.
func (c *City) DataDir() string { return "/var/lib/pol/" + c.Name }

// Founded reports whether the city's DID is recorded.
func (c *City) Founded() bool { return c.DID != "" }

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
