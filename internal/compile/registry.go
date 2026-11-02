package compile

import (
	"github.com/kurtpan666/cclan/internal/spec"
)

// Registry is the public directory of the federation, served by the commons
// portal at /.well-known/cclan/registry.json. Frontends such as zuzalu.ink
// read it to offer "choose your city" at sign-up, and relays read it to know
// which PDS hosts to crawl. It holds no time-dependent state: consumers
// derive a city's phase from its window and status.
type Registry struct {
	Version    int              `json:"version"`
	Federation RegistryFed      `json:"federation"`
	Identity   RegistryIdentity `json:"identity"`
	Commons    RegistryCommons  `json:"commons"`
	Cities     []RegistryCity   `json:"cities"`
}

// RegistryFed describes the federation itself.
type RegistryFed struct {
	Name    string `json:"name"`
	Display string `json:"display"`
	Domain  string `json:"domain"`
	Summary string `json:"summary,omitempty"`
}

// RegistryIdentity is what a PDS or client needs to join the network.
type RegistryIdentity struct {
	DIDMethod  string   `json:"did_method"`
	PLC        string   `json:"plc"`
	AppView    string   `json:"appview"`
	AppViewDID string   `json:"appview_did"`
	Crawlers   []string `json:"crawlers"`
}

// RegistryCommons lists the federation's own endpoints.
type RegistryCommons struct {
	Portal string        `json:"portal,omitempty"`
	PLC    string        `json:"plc,omitempty"`
	Apps   []RegistryApp `json:"apps,omitempty"`
}

// RegistryApp is a named public endpoint.
type RegistryApp struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// RegistryCity is one city-state as the outside world sees it.
type RegistryCity struct {
	Name     string          `json:"name"`
	Display  string          `json:"display"`
	Domain   string          `json:"domain"`
	Kind     string          `json:"kind"`
	Status   string          `json:"status"`
	Summary  string          `json:"summary,omitempty"`
	Location string          `json:"location,omitempty"`
	Timezone string          `json:"timezone"`
	Locales  []string        `json:"locales"`
	Window   *RegistryWindow `json:"window,omitempty"`
	PDS      *RegistryPDS    `json:"pds,omitempty"`
	Portal   string          `json:"portal,omitempty"`
	Apps     []RegistryApp   `json:"apps,omitempty"`
}

// RegistryWindow is a pop-up city's opening and closing day.
type RegistryWindow struct {
	Opens  string `json:"opens"`
	Closes string `json:"closes"`
}

// RegistryPDS is where a city's citizens sign up.
type RegistryPDS struct {
	URL     string   `json:"url"`
	Handles []string `json:"handles"`
	Invites string   `json:"invites"`
}

// BuildRegistry derives the registry from the specs.
func BuildRegistry(repo *spec.Repo) *Registry {
	fed := repo.Federation
	r := &Registry{
		Version: 1,
		Federation: RegistryFed{
			Name: fed.Name, Display: fed.Display, Domain: fed.Domain, Summary: fed.Summary,
		},
		Identity: RegistryIdentity{
			DIDMethod:  fed.Identity.DIDMethod,
			PLC:        fed.Identity.PLC,
			AppView:    fed.Identity.AppView,
			AppViewDID: fed.Identity.AppViewDID,
			Crawlers:   fed.Identity.Crawlers,
		},
		Cities: []RegistryCity{},
	}
	cb := fed.Commons.Blocks
	if cb.Portal != nil {
		r.Commons.Portal = "https://" + cb.Portal.Hostname
	}
	if cb.PLC != nil {
		r.Commons.PLC = "https://" + cb.PLC.Hostname
	}
	r.Commons.Apps = apps(cb.Apps)

	for _, c := range repo.Cities {
		rc := RegistryCity{
			Name: c.Name, Display: c.Display, Domain: c.Domain, Kind: c.Kind, Status: c.Status,
			Summary: c.Summary, Location: c.Location, Timezone: c.Timezone, Locales: c.Locales,
		}
		if c.Opens != nil && c.Closes != nil {
			rc.Window = &RegistryWindow{Opens: c.Opens.String(), Closes: c.Closes.String()}
		}
		if c.Status == spec.StatusActive {
			if p := c.Blocks.PDS; p != nil {
				rc.PDS = &RegistryPDS{URL: "https://" + p.Hostname, Handles: p.Handles, Invites: p.Invites}
			}
			if p := c.Blocks.Portal; p != nil {
				rc.Portal = "https://" + p.Hostname
			}
			rc.Apps = apps(c.Blocks.Apps)
		}
		r.Cities = append(r.Cities, rc)
	}
	return r
}

func apps(list []*spec.App) []RegistryApp {
	var out []RegistryApp
	for _, a := range list {
		if a.Hostname != "" {
			out = append(out, RegistryApp{Name: a.Name, URL: "https://" + a.Hostname})
		}
	}
	return out
}
