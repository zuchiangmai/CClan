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
// the home page lists the cities that are live. Nodes and peers are listed
// with their log keys, so anyone can audit them. Nothing here depends on
// the clock: consumers derive a pop-up's phase from its window.
type Registry struct {
	Version    int            `json:"version"`
	Federation RegistryFed    `json:"federation"`
	Reserved   []string       `json:"reserved"`
	Taken      []string       `json:"taken"`
	Portal     string         `json:"portal,omitempty"`
	Nodes      []RegistryNode `json:"nodes"`
	Peers      []RegistryPeer `json:"peers"`
	Cities     []RegistryCity `json:"cities"`
}

// RegistryFed describes the federation itself.
type RegistryFed struct {
	Name    string `json:"name"`
	Display string `json:"display"`
	Domain  string `json:"domain"`
	Summary string `json:"summary,omitempty"`
}

// RegistryNode is one sibian node of the federation.
type RegistryNode struct {
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Hosting string   `json:"hosting"`
	Region  string   `json:"region,omitempty"`
	Cities  []string `json:"cities"`
	Origin  string   `json:"origin"`
	Log     string   `json:"log,omitempty"`
	Witness string   `json:"witness,omitempty"`
}

// RegistryPeer is a sibian node outside the repository the federation
// witnesses.
type RegistryPeer struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Log     string `json:"log"`
	Witness string `json:"witness"`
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
	Founders []string        `json:"founders,omitempty"`
	ID       string          `json:"id,omitempty"`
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
		Version:    2,
		Federation: RegistryFed{Name: fed.Name, Display: fed.Display, Domain: fed.Domain, Summary: fed.Summary},
		Reserved:   spec.ReservedNames(fed),
		Taken:      []string{},
		Nodes:      []RegistryNode{},
		Peers:      []RegistryPeer{},
		Cities:     []RegistryCity{},
	}
	if p := fed.Commons.Blocks.Portal; p != nil {
		r.Portal = "https://" + p.Hostname
	}
	installed := func(id string) bool { return Installed(repo.Root, id) }

	taken := map[string]bool{}
	for _, n := range repo.Nodes() {
		rn := RegistryNode{Name: n.Name, URL: n.URL(), Hosting: spec.HostShared, Region: n.Region, Cities: []string{}, Origin: n.Origin}
		if !n.Shared() {
			rn.Hosting = spec.HostDedicated
		} else {
			taken[n.Name] = true
		}
		for _, c := range repo.CitiesOn(n) {
			rn.Cities = append(rn.Cities, c.Name)
		}
		if m := n.Host(); m != nil {
			if k, ok := NodeKeys(repo.Root, m.ID); ok {
				rn.Log, rn.Witness = k.Log, k.Witness
			}
		}
		r.Nodes = append(r.Nodes, rn)
	}
	for _, p := range fed.Peers {
		r.Peers = append(r.Peers, RegistryPeer{Name: p.Name, URL: p.URL, Log: p.Log, Witness: p.Witness})
	}

	for _, c := range repo.Cities {
		taken[c.Name] = true
		rc := RegistryCity{
			Name: c.Name, Display: c.Display, About: c.About, Lang: c.Lang, URL: c.URL(), Aliases: c.Aliases,
			Kind: c.Kind, Timezone: c.Timezone, Location: c.Location,
			Hosting: c.Hosting, Region: c.Region, Plan: c.Plan, Apps: c.Apps, Order: c.OrderID,
			Status: c.Status, Stage: c.Stage(installed), Founders: c.Founders, ID: c.ID,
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
