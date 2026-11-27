package spec

import (
	"sort"
	"strings"
)

// The app catalog of zuzalu.ink (catalog.js), which follows the app
// manifests of pol (src/apps/*/manifest.js). An order picks a preset
// and may add or drop optional apps; base apps come with every city and
// planned ones cannot be chosen yet.

// AppStatus says whether an app can be chosen in an order.
type AppStatus string

const (
	AppBase    AppStatus = "base"    // part of every city
	AppReady   AppStatus = "ready"   // optional
	AppPlanned AppStatus = "planned" // announced, not available
)

// CatalogApp is one entry of the catalog.
type CatalogApp struct {
	ID     string
	Status AppStatus
	Name   string // the name zuzalu.ink shows in English
}

// Catalog lists the apps in the order zuzalu.ink shows them.
var Catalog = []CatalogApp{
	{"identity", AppBase, "Identity"},
	{"passport", AppBase, "Passport"},
	{"embassy", AppBase, "Embassy"},
	{"hall", AppBase, "Town hall"},
	{"log", AppBase, "Log"},
	{"agora", AppBase, "Agora"},
	{"garden", AppReady, "Garden"},
	{"events", AppReady, "Events"},
	{"curate", AppReady, "Curate"},
	{"live", AppReady, "Live"},
	{"tape", AppReady, "Recorder"},
	{"archive", AppReady, "Archive"},
	{"echo", AppReady, "Echo"},
	{"sola", AppReady, "Social Layer"},
	{"friends", AppReady, "Friends"},
	{"local", AppReady, "Nearby"},
	{"aide", AppReady, "Aide"},
	{"pay", AppPlanned, "Paid entry"},
	{"booking", AppPlanned, "Bookings"},
}

// Presets are the deployment plans of zuzalu.ink: a default set of apps.
var Presets = map[string][]string{
	"gathering": {"garden", "events", "curate", "live", "tape", "archive", "echo", "friends"},
	"village":   {"garden", "events", "curate", "live", "tape", "archive", "echo", "sola", "friends", "local", "aide"},
	"minimal":   {"garden", "events", "friends"},
}

// PlanCustom marks an app selection that matches no preset.
const PlanCustom = "custom"

// DefaultPlan is what an order starts from.
const DefaultPlan = "gathering"

// CatalogEntry returns the catalog entry of an app id.
func CatalogEntry(id string) (CatalogApp, bool) {
	for _, a := range Catalog {
		if a.ID == id {
			return a, true
		}
	}
	return CatalogApp{}, false
}

// BaseApps lists the apps every city has.
func BaseApps() []string {
	var out []string
	for _, a := range Catalog {
		if a.Status == AppBase {
			out = append(out, a.ID)
		}
	}
	return out
}

// PlanOf names the preset an app set matches, or PlanCustom.
func PlanOf(apps []string) string {
	set := map[string]bool{}
	for _, a := range apps {
		set[a] = true
	}
	for _, name := range sortedKeys(Presets) {
		p := Presets[name]
		if len(p) != len(set) {
			continue
		}
		same := true
		for _, a := range p {
			same = same && set[a]
		}
		if same {
			return name
		}
	}
	return PlanCustom
}

// SortApps puts app ids in catalog order, unknown ones last.
func SortApps(apps []string) []string {
	index := map[string]int{}
	for i, a := range Catalog {
		index[a.ID] = i
	}
	out := append([]string{}, apps...)
	sort.SliceStable(out, func(i, j int) bool {
		a, aok := index[out[i]]
		b, bok := index[out[j]]
		switch {
		case aok && bok:
			return a < b
		case aok != bok:
			return aok
		}
		return out[i] < out[j]
	})
	return out
}

// Host services: the optional rows of pol's host bundle
// (packages/bundle-host) a city may turn on. Each lists the environment
// variables its row reads its API keys from; clan vars asks a steward or
// operator for them once (they may be left empty) and keeps them encrypted.
// near (same-network transfer) is always on and needs no key.
type HostService struct {
	ID   string
	Keys []string
	Name string
}

// Services lists the host services in the order cclan shows them.
var Services = []HostService{
	{"ai", []string{"DEEPSEEK_API_KEY"}, "AI (DeepSeek)"},
	{"stt", []string{"SONIOX_API_KEY"}, "Transcription (Soniox)"},
	{"art", []string{"OPENROUTER_API_KEY"}, "Images (OpenRouter)"},
	{"link", nil, "Link previews"},
	{"geo", nil, "Places"},
	{"social", []string{"NEYNAR_API_KEY", "X_CLIENT_ID", "X_CLIENT_SECRET", "INS_APP_ID", "INS_APP_SECRET"}, "Social accounts"},
	{"sola", nil, "Social Layer sync"},
}

// appServices are the host services an app asks its host for: the
// "svc.<name>" members each market app names in pol (market/*/src), read on
// 2026-11-26. aide has no market source yet and is taken to need ai. Base
// apps are left out (the Embassy uses every service when there is one), so
// the default follows only the optional apps a city picks. It is only a
// default: city.services overrides it.
var appServices = map[string][]string{
	"aide":    {"ai"},
	"archive": {"ai", "link", "stt"},
	"echo":    {"ai"},
	"events":  {"geo", "link", "sola"},
	"garden":  {"link"},
	"live":    {"ai"},
	"sola":    {"sola"},
	"tape":    {"stt"},
}

// ServiceEntry returns the host service with the given id.
func ServiceEntry(id string) (HostService, bool) {
	for _, s := range Services {
		if s.ID == id {
			return s, true
		}
	}
	return HostService{}, false
}

// DefaultServices derives the host services a set of apps needs, in
// Services order.
func DefaultServices(apps []string) []string {
	want := map[string]bool{}
	for _, a := range apps {
		for _, s := range appServices[a] {
			want[s] = true
		}
	}
	var out []string
	for _, s := range Services {
		if want[s.ID] {
			out = append(out, s.ID)
		}
	}
	return out
}

// ServiceKeys lists the environment variables a set of services reads.
func ServiceKeys(services []string) []string {
	var out []string
	for _, id := range services {
		if s, ok := ServiceEntry(id); ok {
			out = append(out, s.Keys...)
		}
	}
	return out
}

func serviceIDs() string {
	var ids []string
	for _, s := range Services {
		ids = append(ids, s.ID)
	}
	return strings.Join(ids, ", ")
}
