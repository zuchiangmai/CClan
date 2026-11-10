package spec

import "sort"

// The app catalog of zuzalu.ink (catalog.js), which follows the app
// manifests of sibian-os (src/apps/*/manifest.js). An order picks a preset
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
