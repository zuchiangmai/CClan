package spec

import (
	"fmt"
	"time"
)

// Phase is where a city is in time. Permanent cities are live once they
// have a node to live on; pop-up cities follow their window and must be
// sunset (backed up and archived) after they close.
type Phase string

const (
	PhaseDraft    Phase = "draft"    // ordered, no node to deploy to yet
	PhaseUpcoming Phase = "upcoming" // pop-up before its window opens
	PhaseLive     Phase = "live"     // permanent, or inside the window
	PhaseSunset   Phase = "sunset"   // pop-up past its window, not yet archived
	PhaseArchived Phase = "archived" // off its node's domains, data kept in backups
)

// Stage is how far an order has come, in the words of zuzalu.ink's
// progress page (/o/<id>): the operator deploys, the host makes the city's
// DID on first start, and `cclan city found` records it.
type Stage string

const (
	StageDraft     Stage = "approved"  // in the repo, waiting for a machine
	StageDeploying Stage = "deploying" // placed on a node clan has not installed yet
	StageReady     Stage = "ready"     // the machine is installed; the city's DID is not recorded yet
	StageLive      Stage = "live"      // founded: the city's DID is recorded
	StageArchived  Stage = "archived"
)

// Deployable reports whether the city has somewhere to run: a shared node,
// or a dedicated node on a declared machine.
func (c *City) Deployable() bool {
	return c.Node != nil && c.Node.Host() != nil
}

// Stage computes the order's stage. installed tells whether clan has
// installed a machine (inventory.json's installedAt), so the stage depends
// on the repository only and the registry stays deterministic.
func (c *City) Stage(installed func(id string) bool) Stage {
	switch {
	case c.Status == StatusArchived:
		return StageArchived
	case !c.Deployable():
		return StageDraft
	case !installed(c.Node.Host().ID):
		return StageDeploying
	case !c.Founded():
		return StageReady
	}
	return StageLive
}

func (c *City) location() *time.Location {
	if loc, err := time.LoadLocation(c.Timezone); err == nil {
		return loc
	}
	return time.UTC
}

// windowBounds returns the first instant of the opening day and the first
// instant after the closing day, in the city's own time zone.
func (c *City) windowBounds() (time.Time, time.Time, bool) {
	if c.Kind != CityPopup || c.Opens == nil || c.Closes == nil {
		return time.Time{}, time.Time{}, false
	}
	loc := c.location()
	o, cl := c.Opens.Time, c.Closes.Time
	start := time.Date(o.Year(), o.Month(), o.Day(), 0, 0, 0, 0, loc)
	end := time.Date(cl.Year(), cl.Month(), cl.Day()+1, 0, 0, 0, 0, loc)
	return start, end, true
}

// Phase computes the city's phase at now.
func (c *City) Phase(now time.Time) Phase {
	if c.Status == StatusArchived {
		return PhaseArchived
	}
	if !c.Deployable() {
		return PhaseDraft
	}
	if start, end, ok := c.windowBounds(); ok {
		switch {
		case now.Before(start):
			return PhaseUpcoming
		case !now.Before(end):
			return PhaseSunset
		}
	}
	return PhaseLive
}

// WindowNote describes the window relative to now, e.g. "opens in 12 days".
func (c *City) WindowNote(now time.Time) string {
	start, end, ok := c.windowBounds()
	if !ok {
		if c.Kind == CityPermanent {
			return "permanent"
		}
		return ""
	}
	days := func(a, b time.Time) int { return int(b.Sub(a).Hours() / 24) }
	switch {
	case now.Before(start):
		return plural(days(now, start)+1, "opens in %d day", "opens in %d days")
	case now.Before(end):
		total := days(start, end)
		return fmt.Sprintf("day %d of %d", days(start, now)+1, total)
	default:
		return plural(days(end, now)+1, "closed %d day ago", "closed %d days ago")
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf(one, n)
	}
	return fmt.Sprintf(many, n)
}
