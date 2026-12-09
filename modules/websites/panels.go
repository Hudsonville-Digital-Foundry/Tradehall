package websites

import (
	"cmp"
	"context"
	"log/slog"
	"slices"

	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/models"
)

// Panel is a section another module adds to a website's page, such as traffic from Cloudflare or
// errors from a tracker. Modules offer panels by implementing PanelProvider.
type Panel struct {
	// Key names the panel, prefixed with the module's ID, such as "cloudflare.traffic".
	Key   string
	Title string
	// Order places the panel among others, lower first.
	Order int
	// Portal shows the panel on the client's portal page too. Load then also runs for contacts, so
	// it must return only what the client may see when user.ClientID is set.
	Portal bool
	// Load returns what the panel shows for the website, or nil to leave it out.
	Load func(ctx context.Context, user *models.User, website Website) (*PanelData, error)
}

// PanelData is what a panel shows: a row of figures, a short list, and a link.
type PanelData struct {
	Stats []Stat `json:"stats"`
	Rows  []Row  `json:"rows"`
	// Note is one line under the figures, such as where they come from.
	Note      string `json:"note,omitempty"`
	Href      string `json:"href,omitempty"`
	LinkLabel string `json:"link_label,omitempty"`
}

// Tone colours a figure: neutral, good, warn, or bad.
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
	Href   string `json:"href,omitempty"`
	Badge  string `json:"badge,omitempty"`
	Tone   Tone   `json:"tone,omitempty"`
}

// PanelProvider is a module that adds panels to website pages.
type PanelProvider interface {
	WebsitePanels() []Panel
}

type loadedPanel struct {
	Key   string     `json:"key"`
	Title string     `json:"title"`
	Data  *PanelData `json:"data"`
}

// panelsFor loads every installed module's panels for the website, in order. A panel that fails
// is logged and left out, so it can't take the page down.
func panelsFor(ctx context.Context, user *models.User, website Website, portal bool) []loadedPanel {
	var panels []Panel
	for _, module := range core.RegistryFrom(ctx).Modules() {
		if provider, ok := module.(PanelProvider); ok {
			panels = append(panels, provider.WebsitePanels()...)
		}
	}
	slices.SortStableFunc(panels, func(a, b Panel) int { return cmp.Compare(a.Order, b.Order) })
	loaded := []loadedPanel{}
	for _, panel := range panels {
		if portal && !panel.Portal {
			continue
		}
		data, err := panel.Load(ctx, user, website)
		if err != nil {
			slog.ErrorContext(ctx, "website panel failed", "panel", panel.Key, "website", website.ID, "error", err)
			continue
		}
		if data != nil {
			loaded = append(loaded, loadedPanel{Key: panel.Key, Title: panel.Title, Data: data})
		}
	}

	return loaded
}

// Find loads a website with its client.
func Find(ctx context.Context, id int64) (Website, error) {
	return model.Query[Website]().With("client").Find(ctx, id)
}
