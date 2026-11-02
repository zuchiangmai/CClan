// Package spec is the CClan data model: one federation (cclan.toml) and any
// number of city-states (cities/<name>.toml), each owning machines and the
// blocks (services) that run on them.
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
const Version = 1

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

// Federation is the network the cities belong to and the commons it runs.
type Federation struct {
	File        string
	Name        string // clan meta.name
	Display     string
	Domain      string // public domain of the commons: portal, registry
	InfraDomain string // clan meta.domain: <machine>.<infra_domain>
	Summary     string
	ACMEEmail   string

	Identity  Identity
	Secrets   Secrets
	Operators []Person
	Commons   Owner
	Lines     Lines
}

// Lines remembers where keys were written, for problems found after parsing.
type Lines map[string]int

// Identity is the atproto network every city's PDS joins.
type Identity struct {
	DIDMethod        string   // "plc" upstream, "zu" for did:zu
	PLC              string   // directory URL
	AppView          string   // PDS_BSKY_APP_VIEW_URL
	AppViewDID       string   // PDS_BSKY_APP_VIEW_DID
	ReportService    string   // PDS_REPORT_SERVICE_URL
	ReportServiceDID string   // PDS_REPORT_SERVICE_DID
	Crawlers         []string // relays notified of new repos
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

// Blocks are the services an owner runs. Cities may run pds, portal, apps
// and opt out of backups; the commons additionally runs plc, backup,
// monitoring and mesh for the whole federation.
type Blocks struct {
	PDS        *PDS
	Portal     *Portal
	PLC        *PLC
	Backup     *Backup
	Monitoring *Monitoring
	Mesh       *Mesh
	Apps       []*App
}

// PDS is an atproto Personal Data Server: where a city's citizens live.
type PDS struct {
	Machine     string
	Hostname    string   // default "pol.<city domain>"
	Handles     []string // handle suffixes, default ".<city domain>"
	Invites     string   // "required" or "open"
	Contact     string
	Port        int
	BlobLimitMB int
	Line        int
}

// Portal is a static site: a city's front door, or the federation directory.
type Portal struct {
	Machine  string
	Hostname string // default: the owner's domain
	Root     string // repo-relative directory with static files
	Redirect string // redirect every request to this URL instead
	Line     int
}

// PLC is the DID directory of the federation (commons only).
type PLC struct {
	Machine  string
	Hostname string // default "plc.<federation domain>"
	Image    string // OCI image of the did-method-plc (or did:zu) server
	Port     int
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

// App is any OCI image a community already runs: CAS, CommunityOS, a bot.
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

// City kinds and statuses.
const (
	CityPermanent  = "permanent"
	CityPopup      = "popup"
	StatusActive   = "active"
	StatusArchived = "archived"
)

// City is a city-state: a permanent community or a pop-up village.
type City struct {
	Owner
	Display  string
	Summary  string
	Kind     string
	Status   string
	Timezone string
	Location string
	Locales  []string
	Opens    *Date
	Closes   *Date
	Lines    Lines
}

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
