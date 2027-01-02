package hub

import (
	"time"
	_ "time/tzdata"
)

// dateBounds is a half-open interval in the requested calendar timezone.
type dateBounds struct {
	start, end time.Time
}

func relativeDateBounds(value any, now time.Time) (dateBounds, bool) {
	options, ok := value.(map[string]any)
	if !ok {
		return dateBounds{}, false
	}
	preset, ok := options["preset"].(string)
	if !ok {
		return dateBounds{}, false
	}
	zone, ok := options["timezone"].(string)
	if !ok || zone == "" || zone == "Local" {
		return dateBounds{}, false
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return dateBounds{}, false
	}
	local := now.In(loc)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 1)
	switch preset {
	case "day", "range":
		day, ok := options["day"].(string)
		if !ok {
			return dateBounds{}, false
		}
		start, err = time.ParseInLocation(time.DateOnly, day, loc)
		if err != nil {
			return dateBounds{}, false
		}
		end = start.AddDate(0, 0, 1)
		if preset == "range" {
			last, _ := options["end"].(string)
			until, e := time.ParseInLocation(time.DateOnly, last, loc)
			if e != nil || until.Before(start) {
				return dateBounds{}, false
			}
			end = until.AddDate(0, 0, 1)
		}
	case "today":
	case "yesterday":
		end = start
		start = start.AddDate(0, 0, -1)
	case "last7days":
		start = start.AddDate(0, 0, -6)
	default:
		return dateBounds{}, false
	}
	return dateBounds{start: start, end: end}, true
}

func (b dateBounds) matches(value any) bool {
	s, ok := value.(string)
	if !ok {
		return false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	return err == nil && !t.Before(b.start) && t.Before(b.end)
}
