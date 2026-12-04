// Package dashboard builds the staff dashboard.
//
// Core and each module add numbers and short lists through their Dashboard method. A Source runs
// only for users holding its permission, so a technician never sees billing totals they can't open.
package dashboard

import (
	"context"
	"time"

	"go.laravel.com/numeric"

	"tradehall/core/models"
)

// Source is one module's contribution to the dashboard.
type Source struct {
	// Order puts lower first. Core's sources use multiples of 5, so a module can sit between them.
	Order int
	// Permission is what a user needs to see this source's widgets. Empty shows them to all staff.
	Permission string
	Load       func(ctx context.Context, user *models.User) ([]Widget, error)
}

// Widget is a Stat or a List.
type Widget interface {
	widget()
}

// Format is how the dashboard writes a stat's value.
type Format string

const (
	Number Format = "number"
	Money  Format = "money"
	Hours  Format = "hours"
)

type Tone string

const (
	Neutral Tone = "neutral"
	// Attention marks something a person should act on, such as overdue invoices.
	Attention Tone = "attention"
	Good      Tone = "good"
)

// Stat is a headline number, such as the total owed.
type Stat struct {
	Kind   string  `json:"kind"`
	Label  string  `json:"label"`
	Value  any     `json:"value"`
	Format Format  `json:"format"`
	Detail *string `json:"detail"`
	Href   *string `json:"href"`
	Tone   Tone    `json:"tone"`
}

func (Stat) widget() {}

func Count(label string, value int64) Stat {
	return Stat{Kind: "stat", Label: label, Value: value, Format: Number, Tone: Neutral}
}

func MoneyStat(label string, value numeric.Decimal) Stat {
	return Stat{Kind: "stat", Label: label, Value: value.String(), Format: Money, Tone: Neutral}
}

func HoursStat(label string, value numeric.Decimal) Stat {
	return Stat{Kind: "stat", Label: label, Value: value.String(), Format: Hours, Tone: Neutral}
}

func (s Stat) WithDetail(detail string) Stat {
	s.Detail = &detail
	return s
}

func (s Stat) WithHref(href string) Stat {
	s.Href = &href
	return s
}

// AttentionIf marks the stat for attention when needsAttention holds.
func (s Stat) AttentionIf(needsAttention bool) Stat {
	if needsAttention {
		s.Tone = Attention
	}
	return s
}

// List is a short list of records to act on, such as tickets waiting on staff.
type List struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// Href is where "View all" goes.
	Href *string `json:"href"`
	// Empty is shown when there are no items.
	Empty string `json:"empty"`
	Items []Item `json:"items"`
}

func (List) widget() {}

func NewList(title, empty string, items []Item) List {
	if items == nil {
		items = []Item{}
	}

	return List{Kind: "list", Title: title, Empty: empty, Items: items}
}

func (l List) WithHref(href string) List {
	l.Href = &href
	return l
}

type Item struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Href   string `json:"href"`
	Badge  *Badge `json:"badge"`
}

func NewItem(title, detail, href string) Item {
	return Item{Title: title, Detail: detail, Href: href}
}

func (i Item) WithBadge(label string, tone Tone) Item {
	i.Badge = &Badge{Label: label, Tone: tone}
	return i
}

type Badge struct {
	Label string `json:"label"`
	Tone  Tone   `json:"tone"`
}

// StartOfWeek returns the Monday of t's week, for "this week" numbers.
func StartOfWeek(t time.Time) time.Time {
	back := (int(t.Weekday()) + 6) % 7

	return time.Date(t.Year(), t.Month(), t.Day()-back, 0, 0, 0, 0, t.Location())
}
