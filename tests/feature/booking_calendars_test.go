package feature_test

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"tradehall/modules/booking"
	"tradehall/tests"
)

const googleCalendarURL = "https://calendar.google.com/calendar/ical/michael%40example.com/private-abc123/basic.ics"

// A dentist appointment Tuesday 10 to 11 AM, and a free all-day reminder Thursday.
const googleICS = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Google Inc//Google Calendar 70.9054//EN\r\n" +
	"BEGIN:VEVENT\r\nUID:dentist@google.com\r\nDTSTAMP:20261201T000000Z\r\n" +
	"DTSTART;TZID=America/New_York:20261208T100000\r\nDTEND;TZID=America/New_York:20261208T110000\r\nSUMMARY:Dentist\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:trash@google.com\r\nDTSTAMP:20261201T000000Z\r\n" +
	"DTSTART;VALUE=DATE:20261210\r\nDTEND;VALUE=DATE:20261211\r\nSUMMARY:Trash day\r\nTRANSP:TRANSPARENT\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

const outlookCalendarURL = "https://outlook.office365.com/owa/calendar/abc/def/calendar.ics"

// A weekly Wednesday 1 PM stand-up in Outlook's Windows time zone name, moved to 3 PM on Dec 16.
const outlookICS = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:Microsoft Exchange Server 2010\r\n" +
	"BEGIN:VTIMEZONE\r\nTZID:Eastern Standard Time\r\nEND:VTIMEZONE\r\n" +
	"BEGIN:VEVENT\r\nUID:standup\r\nDTSTAMP:20261201T000000Z\r\nRRULE:FREQ=WEEKLY;BYDAY=WE\r\n" +
	"DTSTART;TZID=Eastern Standard Time:20261202T130000\r\nDTEND;TZID=Eastern Standard Time:20261202T140000\r\n" +
	"SUMMARY:Busy\r\nX-MICROSOFT-CDO-BUSYSTATUS:BUSY\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:standup\r\nDTSTAMP:20261201T000000Z\r\nRECURRENCE-ID;TZID=Eastern Standard Time:20261216T130000\r\n" +
	"DTSTART;TZID=Eastern Standard Time:20261216T150000\r\nDTEND;TZID=Eastern Standard Time:20261216T160000\r\n" +
	"SUMMARY:Busy\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

type fakeCalendars struct {
	mu     sync.Mutex
	google string
	status int
}

func newFakeCalendars(c *laraveltest.Client) *fakeCalendars {
	f := &fakeCalendars{google: googleICS, status: http.StatusOK}
	httpclienttest.New(c).PreventStrayRequests().
		Respond("calendar.google.com/*", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			f.mu.Lock()
			defer f.mu.Unlock()
			return httpclienttest.Text(f.google).WithStatus(f.status)
		})).
		Respond("outlook.office365.com/*", httpclienttest.Text(outlookICS)).
		Respond("example.com/*", httpclienttest.Text("<html>Not a calendar</html>"))

	return f
}

func openTimes(t *testing.T, c *laraveltest.Client) []booking.Day {
	t.Helper()

	return tests.Page(c.Get("/book/tech-checkup"), "Booking/Public/Book").Prop[[]booking.Day]("days")
}

func slotsOn(days []booking.Day, day string) []string {
	for _, d := range days {
		if d.Date.String() == day {
			slots := make([]string, len(d.Slots))
			for i, slot := range d.Slots {
				slots[i] = slot.Format(time.RFC3339)
			}
			return slots
		}
	}

	return nil
}

func TestBusyTimesOnConnectedCalendarsAreNotOffered(t *testing.T) {
	c := tests.New(t)
	newFakeCalendars(c)
	openBooking(t, c, nil)
	owner := tests.Owner(c)

	c.ActingAs(owner).PostJSON("/settings/calendars", map[string]any{"name": "Personal", "url": googleCalendarURL}).
		AssertRedirect("/settings/calendars")
	c.ActingAs(owner).PostJSON("/settings/calendars", map[string]any{"name": "Work", "url": strings.Replace(outlookCalendarURL, "https://", "webcal://", 1)}).
		AssertRedirect("/settings/calendars")
	c.AssertDatabaseHas("booking_calendars", db.Values{"name": "Work", "host": "outlook.office365.com", "user_id": owner.ID})

	days := openTimes(t, c)
	// The dentist is 10 to 11 Eastern; with the 30-minute gap, the first two-hour start is 11:30.
	if tuesday := slotsOn(days, "2026-12-08"); len(tuesday) == 0 || tuesday[0] != "2026-12-08T16:30:00Z" {
		t.Fatalf("Tuesday = %v", tuesday)
	}
	// The stand-up is 1 to 2 Eastern every Wednesday: 10:30 still ends in time, 2:30 starts after the gap.
	wednesday := slotsOn(days, "2026-12-09")
	if !slices.Contains(wednesday, "2026-12-09T15:30:00Z") || slices.Contains(wednesday, "2026-12-09T16:00:00Z") ||
		slices.Contains(wednesday, "2026-12-09T18:00:00Z") || !slices.Contains(wednesday, "2026-12-09T19:30:00Z") {
		t.Fatalf("Wednesday = %v", wednesday)
	}
	// Dec 16's stand-up moved to 3 PM, so late morning is open and the afternoon isn't.
	moved := slotsOn(days, "2026-12-16")
	if !slices.Contains(moved, "2026-12-16T16:00:00Z") || slices.Contains(moved, "2026-12-16T19:30:00Z") {
		t.Fatalf("Dec 16 = %v", moved)
	}
	if !slices.Contains(slotsOn(days, "2026-12-23"), "2026-12-23T14:00:00Z") || slices.Contains(slotsOn(days, "2026-12-23"), "2026-12-23T18:00:00Z") {
		t.Fatalf("Dec 23 = %v", slotsOn(days, "2026-12-23"))
	}
	// Trash day is marked free, so Thursday is wide open.
	if thursday := slotsOn(days, "2026-12-10"); len(thursday) == 0 || thursday[0] != "2026-12-10T14:00:00Z" {
		t.Fatalf("Thursday = %v", thursday)
	}

	listed := runTool(t, c, owner, "booking_list_calendars", nil)
	if !strings.Contains(listed, "calendar.google.com") || strings.Contains(listed, "private-abc123") {
		t.Fatalf("booking_list_calendars = %s", listed)
	}
	res := tests.Page(c.ActingAs(owner).Get("/settings/calendars"), "Booking/Calendars")
	if strings.Contains(res.Body, "private-abc123") {
		t.Fatal("the secret address reached the page")
	}
}

func TestABadCalendarAddressSaysWhatToFix(t *testing.T) {
	c := tests.New(t)
	fake := newFakeCalendars(c)
	openBooking(t, c, nil)
	owner := tests.Owner(c)

	for _, address := range []string{"http://calendar.google.com/basic.ics", "https://127.0.0.1/basic.ics", "https://example.com/page", "not a url"} {
		c.ActingAs(owner).From("/settings/calendars").PostJSON("/settings/calendars", map[string]any{"url": address}).
			AssertRedirectBackWithErrors("url")
	}
	fake.status = http.StatusNotFound
	c.ActingAs(owner).From("/settings/calendars").PostJSON("/settings/calendars", map[string]any{"url": googleCalendarURL}).
		AssertRedirectBackWithErrors("url")
	c.AssertDatabaseCount("booking_calendars", 0)

	c.ActingAs(tests.StaffWith(c, "booking.appointments.view")).Get("/settings/calendars").AssertForbidden()
}

func TestAFailedReadKeepsTheLastBusyTimes(t *testing.T) {
	c := tests.New(t)
	fake := newFakeCalendars(c)
	openBooking(t, c, nil)
	owner := tests.Owner(c)
	runTool(t, c, owner, "booking_add_calendar", map[string]any{"url": googleCalendarURL})

	fake.mu.Lock()
	fake.status = http.StatusForbidden
	fake.mu.Unlock()
	if out := runTool(t, c, owner, "booking_sync_calendars", nil); !strings.Contains(out, `"failed":1`) {
		t.Fatalf("booking_sync_calendars = %s", out)
	}
	c.AssertDatabaseCount("booking_busy_times", 1)
	if tuesday := slotsOn(openTimes(t, c), "2026-12-08"); tuesday[0] != "2026-12-08T16:30:00Z" {
		t.Fatalf("Tuesday = %v", tuesday)
	}

	// Once the dentist is cancelled and the calendar reads again, Tuesday morning opens.
	fake.mu.Lock()
	fake.status, fake.google = http.StatusOK, strings.Replace(googleICS, "SUMMARY:Dentist", "SUMMARY:Dentist\r\nSTATUS:CANCELLED", 1)
	fake.mu.Unlock()
	c.ActingAs(owner).PostJSON("/settings/calendars/syncs", map[string]any{}).AssertRedirect("/settings/calendars")
	if tuesday := slotsOn(openTimes(t, c), "2026-12-08"); tuesday[0] != firstSlot {
		t.Fatalf("Tuesday = %v", tuesday)
	}
	c.AssertDatabaseHas("booking_calendars", db.Values{"last_error": nil})
}

func TestBlockedDatesCantBeBooked(t *testing.T) {
	c := tests.New(t)
	openBooking(t, c, nil)
	owner := tests.Owner(c)

	runTool(t, c, owner, "booking_block_dates", map[string]any{"dates": []map[string]any{
		{"date": "2026-12-24", "label": "Christmas Eve"}, {"date": "2026-12-25", "label": "Christmas"}, {"date": "2027-01-01"},
	}})
	days := openTimes(t, c)
	for _, day := range []string{"2026-12-24", "2026-12-25", "2027-01-01"} {
		if slotsOn(days, day) != nil {
			t.Fatalf("%s is blocked but offered", day)
		}
	}
	bookCheckup(c, "2026-12-24T14:00:00Z", "dana@lakeshore.example")
	c.AssertDatabaseCount("appointments", 0)

	runTool(t, c, owner, "booking_unblock_dates", map[string]any{"dates": []string{"2026-12-24"}})
	if slotsOn(openTimes(t, c), "2026-12-24") == nil {
		t.Fatal("Dec 24 should be open again")
	}

	settings := map[string]any{
		"enabled": true, "timezone": "America/Detroit", "hours": defaultHours(), "buffer_minutes": 30,
		"notice_hours": 24, "window_days": 30, "notify_email": "",
		"blocked_dates": []map[string]any{{"date": "12/31/2026", "label": ""}},
	}
	c.ActingAs(owner).From("/settings/booking").PutJSON("/settings/booking", settings).AssertRedirectBackWithErrors("blocked_dates")
	settings["blocked_dates"] = []map[string]any{{"date": "2026-12-31", "label": " New Year's Eve "}, {"date": "2026-12-31", "label": ""}}
	c.ActingAs(owner).PutJSON("/settings/booking", settings).AssertRedirect("/settings/booking")
	options, err := booking.CurrentOptions(c.Context())
	if err != nil || len(options.BlockedDates) != 1 || options.BlockedDates[0].Label != "New Year's Eve" {
		t.Fatalf("blocked dates = %v, %v", options.BlockedDates, err)
	}
}

func defaultHours() []map[string]string {
	hours := make([]map[string]string, 7)
	for day := range hours {
		hours[day] = map[string]string{"start": "", "end": ""}
		if day > 0 && day < 6 {
			hours[day] = map[string]string{"start": "09:00", "end": "17:00"}
		}
	}

	return hours
}
