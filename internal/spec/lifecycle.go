package spec

import (
	"fmt"
	"time"
)

// Phase is where a city is in its life. Permanent cities are live once they
// have machines; pop-up cities follow their window and must be sunset (backed
// up and archived) after they close.
type Phase string

const (
	PhaseDraft    Phase = "draft"    // declared, no machines yet
	PhaseUpcoming Phase = "upcoming" // pop-up before its window opens
	PhaseLive     Phase = "live"     // permanent, or inside the window
	PhaseSunset   Phase = "sunset"   // pop-up past its window, not yet archived
	PhaseArchived Phase = "archived" // removed from the inventory, data kept in backups
)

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
	if len(c.Machines) == 0 {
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
