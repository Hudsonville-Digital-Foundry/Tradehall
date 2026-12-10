package reports

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"go.laravel.com/date"

	"tradehall/core"
)

// Period is the calendar month a report covers.
type Period struct {
	// Month is the month as 2026-11.
	Month string `json:"month"`
	// From and To are the month's first and last days.
	From date.Date `json:"from"`
	To   date.Date `json:"to"`
}

// PeriodOf is the month named like 2026-11.
func PeriodOf(month string) (Period, error) {
	first, err := date.Parse(month + "-01")
	if err != nil {
		return Period{}, fmt.Errorf("the month %q isn't like 2026-11", month)
	}

	return Period{Month: month, From: first, To: first.AddMonths(1).AddDays(-1)}, nil
}

// LastMonth is the month before today's.
func LastMonth(ctx context.Context) Period {
	today := date.Today(ctx)
	first := date.Date{Year: today.Year, Month: today.Month, Day: 1}
	period, _ := PeriodOf(first.AddMonths(-1).Format("2006-01"))

	return period
}

// Start and End bound the month in the app's time zone, End being the first moment after it.
func (p Period) Start(ctx context.Context) time.Time {
	return p.From.In(date.Now(ctx).Location())
}

func (p Period) End(ctx context.Context) time.Time {
	return p.To.AddDays(1).In(date.Now(ctx).Location())
}

// Label is the month as people write it, such as November 2026.
func (p Period) Label() string {
	return p.From.Format("January 2006")
}

// Section is part of a client's monthly report that a module adds, such as support tickets or
// website uptime. Modules offer sections by implementing SectionProvider. Everything a section
// returns is sent to the client, so it must hold only what the client may see.
type Section struct {
	// Key names the section, prefixed with the module's ID, such as "support.tickets".
	Key   string
	Title string
	// Order places the section among others, lower first.
	Order int
	// Load returns what the section shows for the client's month, or nil to leave it out.
	Load func(ctx context.Context, clientID int64, period Period) (*SectionData, error)
}

// SectionData is what a section shows: a sentence, a row of figures, and a short list.
type SectionData struct {
	Summary string `json:"summary,omitempty"`
	Stats   []Stat `json:"stats"`
	Rows    []Row  `json:"rows"`
}

// Tone colours a figure or badge: neutral, good, warn, or bad.
type Tone string

const (
	Neutral Tone = "neutral"
	Good    Tone = "good"
	Warn    Tone = "warn"
	Bad     Tone = "bad"
)

type Stat struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	Detail string `json:"detail,omitempty"`
	Tone   Tone   `json:"tone,omitempty"`
}

type Row struct {
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
	Badge  string `json:"badge,omitempty"`
	Tone   Tone   `json:"tone,omitempty"`
}

// SectionProvider is a module that adds sections to monthly client reports.
type SectionProvider interface {
	ReportSections() []Section
}

// Loaded is a section as a report stores it.
type Loaded struct {
	Key   string       `json:"key"`
	Title string       `json:"title"`
	Data  *SectionData `json:"data"`
}

// available is every installed module's sections, in order.
func available(ctx context.Context) []Section {
	var sections []Section
	for _, module := range core.RegistryFrom(ctx).Modules() {
		if provider, ok := module.(SectionProvider); ok {
			sections = append(sections, provider.ReportSections()...)
		}
	}
	slices.SortStableFunc(sections, func(a, b Section) int { return cmp.Compare(a.Order, b.Order) })

	return sections
}

// SectionChoices are the sections a report can hold, for turning some off.
func SectionChoices(ctx context.Context) []map[string]string {
	choices := []map[string]string{}
	for _, section := range available(ctx) {
		choices = append(choices, map[string]string{"key": section.Key, "title": section.Title})
	}

	return choices
}

// load runs every installed module's sections for the client's month, in order, leaving out
// the skipped ones. A section that fails is logged and left out, so one module can't stop the report.
func load(ctx context.Context, clientID int64, period Period, skip []string) []Loaded {
	loaded := []Loaded{}
	for _, section := range available(ctx) {
		if slices.Contains(skip, section.Key) {
			continue
		}
		data, err := section.Load(ctx, clientID, period)
		if err != nil {
			slog.ErrorContext(ctx, "report section failed", "section", section.Key, "client", clientID, "error", err)
			continue
		}
		if data != nil {
			if data.Stats == nil {
				data.Stats = []Stat{}
			}
			if data.Rows == nil {
				data.Rows = []Row{}
			}
			loaded = append(loaded, Loaded{Key: section.Key, Title: section.Title, Data: data})
		}
	}

	return loaded
}
