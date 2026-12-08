package booking

import (
	"fmt"
	"strings"
	"time"
)

// calendar writes appointments as an iCalendar file, for an email attachment or the feed.
func calendar(business, method string, events ...calendarEvent) string {
	var b strings.Builder
	line := func(text string) { b.WriteString(fold(text) + "\r\n") }

	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//Tradehall//Booking//EN")
	line("CALSCALE:GREGORIAN")
	if method != "" {
		line("METHOD:" + method)
	}
	line("X-WR-CALNAME:" + escape(business+" bookings"))
	for _, e := range events {
		line("BEGIN:VEVENT")
		line("UID:" + e.UID)
		line("DTSTAMP:" + stamp(e.Stamp))
		line("DTSTART:" + stamp(e.Start))
		line("DTEND:" + stamp(e.End))
		line("SUMMARY:" + escape(e.Summary))
		if e.Description != "" {
			line("DESCRIPTION:" + escape(e.Description))
		}
		if e.URL != "" {
			line("URL:" + e.URL)
		}
		if e.Cancelled {
			line("STATUS:CANCELLED")
		} else {
			line("STATUS:CONFIRMED")
		}
		line("END:VEVENT")
	}
	line("END:VCALENDAR")

	return b.String()
}

type calendarEvent struct {
	UID         string
	Stamp       time.Time
	Start, End  time.Time
	Summary     string
	Description string
	URL         string
	Cancelled   bool
}

func stamp(t time.Time) string {
	return t.UTC().Format("20060102T150405Z")
}

func escape(text string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`).Replace(text)
}

// fold breaks lines longer than 75 octets, as RFC 5545 asks.
func fold(text string) string {
	if len(text) <= 75 {
		return text
	}
	var b strings.Builder
	for len(text) > 75 {
		cut := 75
		for cut > 0 && !isRuneStart(text[cut]) {
			cut--
		}
		b.WriteString(text[:cut] + "\r\n ")
		text = text[cut:]
	}
	b.WriteString(text)

	return b.String()
}

func isRuneStart(c byte) bool {
	return c&0xC0 != 0x80
}

func appointmentUID(appointment Appointment) string {
	return fmt.Sprintf("appointment-%d@tradehall", appointment.ID)
}
