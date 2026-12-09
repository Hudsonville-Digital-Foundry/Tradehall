package booking

import (
	"bytes"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-ical"
)

// span is a stretch of busy time.
type span struct {
	start, end time.Time
}

// maxOccurrences caps how many times one repeating event counts inside the sync window.
const maxOccurrences = 2_000

// busyTimes reads an iCalendar file and returns the stretches between from and to that its
// events keep busy, in UTC, merged and in order. Events marked free (TRANSP:TRANSPARENT, as
// Google sends for all-day events by default, or Outlook's "Free"), cancelled events, and
// Tradehall's own bookings from its feed are skipped. Floating times and time zones Go doesn't
// know are read in loc.
func busyTimes(file []byte, loc *time.Location, from, to time.Time) ([]span, error) {
	calendar, err := ical.NewDecoder(bytes.NewReader(file)).Decode()
	if err != nil {
		return nil, err
	}

	events := calendar.Events()
	moved := map[string][]time.Time{}
	for _, event := range events {
		normalize(event.Component)
		if id := event.Props.Get(ical.PropRecurrenceID); id != nil {
			uid, _ := event.Props.Text(ical.PropUID)
			if at, err := id.DateTime(loc); err == nil {
				moved[uid] = append(moved[uid], at)
			}
		}
	}

	busy := []span{}
	for _, event := range events {
		if !blocksTime(event) {
			continue
		}
		start, err := event.DateTimeStart(loc)
		if err != nil {
			continue
		}
		end, err := event.DateTimeEnd(loc)
		if err != nil || !end.After(start) {
			continue
		}
		length := end.Sub(start)
		add := func(start time.Time) {
			if s, e := start, start.Add(length); s.Before(to) && e.After(from) {
				busy = append(busy, span{start: s.UTC(), end: e.UTC()})
			}
		}

		if event.Props.Get(ical.PropRecurrenceID) != nil {
			add(start)
			continue
		}
		rules, err := event.RecurrenceSet(loc)
		if err != nil {
			continue
		}
		if rules == nil {
			add(start)
			continue
		}
		uid, _ := event.Props.Text(ical.PropUID)
		occurrences := rules.Between(from.Add(-length), to, true)
		for _, occurrence := range occurrences[:min(len(occurrences), maxOccurrences)] {
			if !slices.ContainsFunc(moved[uid], occurrence.Equal) {
				add(occurrence)
			}
		}
	}

	return merge(busy), nil
}

func blocksTime(event ical.Event) bool {
	if status, _ := event.Props.Text(ical.PropStatus); strings.EqualFold(status, "CANCELLED") {
		return false
	}
	if transparency, _ := event.Props.Text(ical.PropTransparency); strings.EqualFold(transparency, "TRANSPARENT") {
		return false
	}
	if free, _ := event.Props.Text("X-MICROSOFT-CDO-BUSYSTATUS"); strings.EqualFold(free, "FREE") {
		return false
	}
	uid, _ := event.Props.Text(ical.PropUID)

	return !(strings.HasPrefix(uid, "appointment-") && strings.HasSuffix(uid, "@tradehall"))
}

// normalize fixes what the iCal reader can't take as sent: Windows time zone names from Outlook,
// time zones Go doesn't know, and comma-separated exception dates.
func normalize(component *ical.Component) {
	for _, name := range []string{ical.PropDateTimeStart, ical.PropDateTimeEnd, ical.PropRecurrenceID, ical.PropExceptionDates, ical.PropRecurrenceDates} {
		props := component.Props[name]
		fixed := make([]ical.Prop, 0, len(props))
		for _, prop := range props {
			if tzid := prop.Params.Get(ical.PropTimezoneID); tzid != "" {
				if zone := ianaZone(tzid); zone != "" {
					prop.Params.Set(ical.PropTimezoneID, zone)
				} else {
					prop.Params.Del(ical.PropTimezoneID)
				}
			}
			for value := range strings.SplitSeq(prop.Value, ",") {
				one := prop
				one.Value = strings.TrimSpace(value)
				fixed = append(fixed, one)
			}
		}
		if len(fixed) > 0 {
			component.Props[name] = fixed
		}
	}
}

// ianaZone returns a zone Go can load for a TZID, or "" when there's none.
func ianaZone(tzid string) string {
	tzid = strings.Trim(tzid, `"`)
	if zone, ok := windowsZones[tzid]; ok {
		return zone
	}
	if _, err := time.LoadLocation(tzid); err == nil {
		return tzid
	}

	return ""
}

// windowsZones maps the Windows time zone names Outlook and Exchange send to IANA names.
var windowsZones = map[string]string{
	"Eastern Standard Time":          "America/New_York",
	"US Eastern Standard Time":       "America/Indiana/Indianapolis",
	"Central Standard Time":          "America/Chicago",
	"Mountain Standard Time":         "America/Denver",
	"US Mountain Standard Time":      "America/Phoenix",
	"Pacific Standard Time":          "America/Los_Angeles",
	"Alaskan Standard Time":          "America/Anchorage",
	"Hawaiian Standard Time":         "Pacific/Honolulu",
	"Atlantic Standard Time":         "America/Halifax",
	"Newfoundland Standard Time":     "America/St_Johns",
	"Canada Central Standard Time":   "America/Regina",
	"UTC":                            "UTC",
	"GMT Standard Time":              "Europe/London",
	"Greenwich Standard Time":        "Atlantic/Reykjavik",
	"W. Europe Standard Time":        "Europe/Berlin",
	"Central Europe Standard Time":   "Europe/Budapest",
	"Central European Standard Time": "Europe/Warsaw",
	"Romance Standard Time":          "Europe/Paris",
	"E. Europe Standard Time":        "Europe/Chisinau",
	"FLE Standard Time":              "Europe/Kiev",
	"India Standard Time":            "Asia/Kolkata",
	"China Standard Time":            "Asia/Shanghai",
	"Tokyo Standard Time":            "Asia/Tokyo",
	"AUS Eastern Standard Time":      "Australia/Sydney",
}

// merge sorts spans and joins any that overlap or touch.
func merge(spans []span) []span {
	slices.SortFunc(spans, func(a, b span) int { return a.start.Compare(b.start) })
	merged := []span{}
	for _, s := range spans {
		if n := len(merged); n > 0 && !s.start.After(merged[n-1].end) {
			if s.end.After(merged[n-1].end) {
				merged[n-1].end = s.end
			}
			continue
		}
		merged = append(merged, s)
	}

	return merged
}
