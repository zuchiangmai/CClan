package compile

import (
	"sort"

	"github.com/zuchiangmai/cclan/internal/spec"
)

// Registry is the public directory of the federation, served by the
// commons portal at /.well-known/cclan/registry.json. It is the contract
// with zuzalu.ink: /api/check answers from taken and reserved (every name
// `cclan city new` refuses, the built-in ones included), the order
// progress page (/o/<id>) finds its city by order and shows its stage, and
// the home page lists the cities that are live, with their DIDs so a
// client can resolve each one in the did:zu directory. Nothing here depends
// on the clock: consumers derive a pop-up's phase from its window.
type Registry struct {
	Version    int            `json:"version"`
	Federation RegistryFed    `json:"federation"`
	Reserved   []string       `json:"reserved"`
	Taken      []string       `json:"taken"`
	Portal     string         `json:"portal,omitempty"`
	Directory  string         `json:"directory"`
	Nodes      []RegistryNode `json:"nodes"`
	Cities     []RegistryCity `json:"cities"`
}

// RegistryFed describes the federation itself.
type RegistryFed struct {
	Name    string `json:"name"`
	Display string `json:"display"`
	Domain  string `json:"domain"`
	Summary string `json:"summary,omitempty"`
}

// RegistryNode is one machine that runs pol hosts for the federation.
type RegistryNode struct {
	Name     string   `json:"name"`
	Hosting  string   `json:"hosting"`
	Region   string   `json:"region,omitempty"`
	Capacity int      `json:"capacity,omitempty"`
	Cities   []string `json:"cities"`
}

// RegistryCity is one city-state as the outside world sees it. The
// organizer's contact and note stay in the repository.
type RegistryCity struct {
	Name     string          `json:"name"`
	Display  string          `json:"display"`
	About    string          `json:"about,omitempty"`
	Lang     string          `json:"lang"`
	URL      string          `json:"url"`
	Aliases  []string        `json:"aliases,omitempty"`
	Kind     string          `json:"kind"`
	Window   *RegistryWindow `json:"window,omitempty"`
	Timezone string          `json:"timezone"`
	Location string          `json:"location,omitempty"`
	Hosting  string          `json:"hosting"`
	Node     string          `json:"node,omitempty"`
	Region   string          `json:"region,omitempty"`
	Plan     string          `json:"plan"`
	Apps     []string        `json:"apps"`
	Order    string          `json:"order,omitempty"`
	Status   string          `json:"status"`
	Stage    spec.Stage      `json:"stage"`
	Admit    string          `json:"admit"`
	Handles  bool            `json:"handles,omitempty"`
	DID      string          `json:"did,omitempty"`
}

// RegistryWindow is a pop-up city's opening and closing day.
type RegistryWindow struct {
	Opens  string `json:"opens"`
	Closes string `json:"closes"`
}

// BuildRegistry derives the registry from the specs.
func BuildRegistry(repo *spec.Repo) *Registry {
	fed := repo.Federation
	r := &Registry{
		Version:    spec.Version,
		Federation: RegistryFed{Name: fed.Name, Display: fed.Display, Domain: fed.Domain, Summary: fed.Summary},
		Reserved:   spec.ReservedNames(fed),
		Taken:      []string{},
		Directory:  fed.Pol.Directory,
		Nodes:      []RegistryNode{},
		Cities:     []RegistryCity{},
	}
	if p := fed.Commons.Blocks.Portal; p != nil {
		r.Portal = "https://" + p.Hostname
	}
	installed := func(id string) bool { return Installed(repo.Root, id) }

	taken := map[string]bool{}
	for _, n := range repo.Nodes() {
		rn := RegistryNode{Name: n.Name, Hosting: spec.HostShared, Region: n.Region, Capacity: n.Capacity, Cities: []string{}}
		if !n.Shared() {
			rn.Hosting = spec.HostDedicated
		} else {
			taken[n.Name] = true
		}
		for _, c := range repo.CitiesOn(n) {
			rn.Cities = append(rn.Cities, c.Name)
		}
		r.Nodes = append(r.Nodes, rn)
	}

	for _, c := range repo.Cities {
		taken[c.Name] = true
		rc := RegistryCity{
			Name: c.Name, Display: c.Display, About: c.About, Lang: c.Lang, URL: c.URL(), Aliases: c.Aliases,
			Kind: c.Kind, Timezone: c.Timezone, Location: c.Location,
			Hosting: c.Hosting, Region: c.Region, Plan: c.Plan, Apps: c.Apps, Order: c.OrderID,
			Status: c.Status, Stage: c.Stage(installed), Admit: c.Admit, Handles: c.Handles, DID: c.DID,
		}
		if rc.Apps == nil {
			rc.Apps = []string{}
		}
		if c.Node != nil {
			rc.Node = c.Node.Name
			if rc.Region == "" {
				rc.Region = c.Node.Region
			}
		}
		if c.Opens != nil && c.Closes != nil {
			rc.Window = &RegistryWindow{Opens: c.Opens.String(), Closes: c.Closes.String()}
		}
		r.Cities = append(r.Cities, rc)
	}
	r.Taken = keysOf(taken)
	sort.Strings(r.Taken)
	return r
}
