package booking

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"tradehall/core/netguard"
)

// Calendar is someone's own calendar, read from its secret iCal address, whose busy times the
// booking page keeps free.
type Calendar struct {
	ID     int64  `json:"id"`
	UserID int64  `json:"user_id"`
	Name   string `json:"name"`
	// URL is the secret address, encrypted with APP_KEY. Anyone with it can read the calendar, so
	// it never leaves the server.
	URL crypt.Encrypted[string] `json:"-"`
	// Host is where the address points, such as calendar.google.com, so people can tell them apart.
	Host      string     `json:"host"`
	BusyCount int        `json:"busy_count" db:",default"`
	SyncedAt  *time.Time `json:"synced_at"`
	LastError *string    `json:"last_error"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func (Calendar) TableName() string { return "booking_calendars" }

// BusyTime is a stretch a connected calendar is busy, as of its last sync.
type BusyTime struct {
	ID         int64     `json:"id"`
	CalendarID int64     `json:"calendar_id"`
	StartsAt   time.Time `json:"starts_at"`
	EndsAt     time.Time `json:"ends_at"`
}

func (BusyTime) TableName() string { return "booking_busy_times" }

func createCalendarTables(ctx context.Context) error {
	err := schema.Create(ctx, "booking_calendars", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("url")
		table.String("host")
		table.Integer("busy_count").Default(0)
		table.Timestamp("synced_at").Nullable()
		table.Text("last_error").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "booking_busy_times", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("calendar_id").References("booking_calendars").CascadeOnDelete()
		table.Timestamp("starts_at")
		table.Timestamp("ends_at")

		table.Index("ends_at", "starts_at")
	})
}

// BadAddress is a calendar address Tradehall won't read, with what to fix.
type BadAddress struct{ Message string }

func (e *BadAddress) Error() string { return e.Message }

// syncAhead is how far ahead busy times are kept: the longest booking window allowed, plus a day.
const syncAhead = 181 * 24 * time.Hour

// calendarAddress checks a pasted address and turns webcal:// into https://. It refuses plain
// http, since the address is a secret, and addresses on this network, since staff shouldn't be
// able to point the server at itself.
func calendarAddress(raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	if rest, ok := strings.CutPrefix(raw, "webcal://"); ok {
		raw = "https://" + rest
	}
	address, err := url.Parse(raw)
	if err != nil || address.Host == "" {
		return "", "", &BadAddress{Message: "Paste the calendar's full secret address, starting with https://."}
	}
	if address.Scheme != "https" {
		return "", "", &BadAddress{Message: "The address must start with https:// (or webcal://)."}
	}
	host := address.Hostname()
	if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", "", &BadAddress{Message: "Tradehall only reads calendars on the internet."}
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()) {
		return "", "", &BadAddress{Message: "Tradehall only reads calendars on the internet."}
	}

	return address.String(), host, nil
}

// AddCalendar reads a calendar for the first time and saves it, so its busy times count at once.
// A *BadAddress error says what's wrong with the address; nothing is saved then.
func AddCalendar(ctx context.Context, userID int64, name, address string) (Calendar, error) {
	address, host, err := calendarAddress(address)
	if err != nil {
		return Calendar{}, err
	}
	busy, err := readCalendar(ctx, address)
	if bad := (*unreadable)(nil); errors.As(err, &bad) {
		return Calendar{}, &BadAddress{Message: bad.message}
	} else if err != nil {
		return Calendar{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = host
	}
	calendar := Calendar{UserID: userID, Name: name, URL: crypt.NewEncrypted(address), Host: host}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &calendar); err != nil {
			return err
		}
		return saveBusy(ctx, &calendar, busy)
	})

	return calendar, err
}

// SyncCalendar reads a calendar again and replaces its busy times. When the read fails, the error
// is kept on the calendar and its last busy times stay, so a hiccup doesn't open booked time.
func SyncCalendar(ctx context.Context, calendar *Calendar) error {
	busy, err := readCalendar(ctx, calendar.URL.Value)
	if bad := (*unreadable)(nil); errors.As(err, &bad) {
		message := bad.message
		calendar.LastError = &message
		_, updateErr := db.Table("booking_calendars").WhereEq("id", calendar.ID).Update(ctx, db.Values{"last_error": message, "updated_at": date.Now(ctx)})

		return errors.Join(err, updateErr)
	} else if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		return saveBusy(ctx, calendar, busy)
	})
}

// SyncCalendars reads every connected calendar and returns how many it read and how many failed.
func SyncCalendars(ctx context.Context) (int, int, error) {
	calendars, err := model.Query[Calendar]().OrderBy("id").Get(ctx)
	if err != nil {
		return 0, 0, err
	}
	failed := 0
	for i := range calendars {
		if err := SyncCalendar(ctx, &calendars[i]); err != nil {
			var bad *unreadable
			if !errors.As(err, &bad) {
				return 0, 0, err
			}
			failed++
		}
	}

	return len(calendars), failed, nil
}

func saveBusy(ctx context.Context, calendar *Calendar, busy []span) error {
	if _, err := db.Table("booking_busy_times").WhereEq("calendar_id", calendar.ID).Delete(ctx); err != nil {
		return err
	}
	rows := make([]db.Values, len(busy))
	for i, b := range busy {
		rows[i] = db.Values{"calendar_id": calendar.ID, "starts_at": b.start, "ends_at": b.end}
	}
	for chunk := range chunks(rows, 200) {
		if err := db.Table("booking_busy_times").Insert(ctx, chunk...); err != nil {
			return err
		}
	}
	return model.Update(ctx, calendar, db.Values{"busy_count": len(busy), "synced_at": date.Now(ctx), "last_error": nil})
}

func chunks[T any](rows []T, size int) func(func([]T) bool) {
	return func(yield func([]T) bool) {
		for len(rows) > 0 {
			n := min(size, len(rows))
			if !yield(rows[:n]) {
				return
			}
			rows = rows[n:]
		}
	}
}

// unreadable is a calendar Tradehall couldn't fetch or make sense of, said for people.
type unreadable struct{ message string }

func (e *unreadable) Error() string { return e.message }

const maxCalendarBytes = 10 << 20

func readCalendar(ctx context.Context, address string) ([]span, error) {
	response, err := httpclient.Accept("text/calendar").Timeout(30*time.Second).Transport(netguard.Shared()).Get(ctx, address)
	if err != nil {
		return nil, &unreadable{message: "Couldn't reach the calendar. Check the address and try again."}
	}
	switch {
	case response.Status == 401 || response.Status == 403 || response.Status == 404:
		return nil, &unreadable{message: fmt.Sprintf("The calendar answered %d, so the address may have been reset. Copy the secret address again.", response.Status)}
	case !response.Successful():
		return nil, &unreadable{message: fmt.Sprintf("The calendar answered %d.", response.Status)}
	case len(response.Body) > maxCalendarBytes:
		return nil, &unreadable{message: "The calendar is larger than 10 MB, so Tradehall won't read it."}
	}
	options, err := CurrentOptions(ctx)
	if err != nil {
		return nil, err
	}
	now := date.Now(ctx)
	busy, err := busyTimes(response.Body, options.Location(), now.Add(-24*time.Hour), now.Add(syncAhead))
	if err != nil {
		return nil, &unreadable{message: "That address didn't return a calendar. Use the secret address in iCal format (it ends in .ics)."}
	}

	return busy, nil
}
