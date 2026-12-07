package core

import (
	"context"
	"slices"

	"tradehall/core/models"
)

// TourStep is one stop on the welcome tour. The tour visits Href, which must be one of the
// module's sidebar pages, and shows the step in a card there. People who don't have the page in
// their sidebar, because of their role or because the owner turned the feature off, skip the step.
type TourStep struct {
	// Key names the step, so a paused tour can pick up where it stopped. Keep it stable.
	Key   string `json:"key"`
	Title string `json:"title"`
	// Body says what the page is for, in two or three plain sentences.
	Body string `json:"body"`
	// Try suggests one thing to do on the page, which works in the public demo too.
	Try  string `json:"try,omitzero"`
	Href string `json:"href,omitzero"`
	// Permission hides the step from people without it, on top of the page's own check.
	Permission string `json:"-"`
}

// TourFor returns the welcome tour for the user: core's welcome, a stop for each page in their
// sidebar that offers one, in sidebar order, then search, settings, and a closing step. Staff get
// the staff tour and client contacts the portal's.
func (r *Registry) TourFor(ctx context.Context, user *models.User) ([]TourStep, error) {
	navigation, err := r.NavigationFor(ctx, user)
	if err != nil {
		return nil, err
	}
	position := func(href string) int {
		return slices.IndexFunc(navigation, func(item NavItem) bool { return item.Href == href })
	}

	first, last := coreTour(user)
	pages := []TourStep{}
	for _, module := range r.modules {
		if user.IsStaff() {
			pages = append(pages, module.Tour()...)
		} else {
			pages = append(pages, module.PortalTour()...)
		}
	}
	if user.IsStaff() {
		pages = append(pages, clientsStep)
	}
	pages = slices.DeleteFunc(pages, func(step TourStep) bool { return position(step.Href) < 0 })
	slices.SortStableFunc(pages, func(a, b TourStep) int { return position(a.Href) - position(b.Href) })

	return permitted(ctx, user, append(append(first, pages...), last...), func(step TourStep) string { return step.Permission })
}

var clientsStep = TourStep{
	Key:   "clients",
	Title: "Clients",
	Body: "Each client has one page with their contacts, notes, and recent activity, plus a tab for each " +
		"kind of work you do for them: tickets, time, quotes, invoices, projects, and more.",
	Try:  "Open a client and look through the tabs along the top.",
	Href: "/clients",
}

// coreTour returns the steps that open and close the tour. The welcome step's title gets the
// business's name in handlers/tour.
func coreTour(user *models.User) (first, last []TourStep) {
	if !user.IsStaff() {
		return []TourStep{portalWelcome}, []TourStep{portalSettings, portalDone}
	}

	return []TourStep{staffWelcome}, []TourStep{staffSearch, staffSettings, staffDone}
}

var (
	staffWelcome = TourStep{
		Key:   "welcome",
		Title: "Welcome",
		Body: "This short tour stops at each part of the app you can use and takes about two minutes. " +
			"You can close it whenever you like and pick it up later from Take the tour at the bottom of the sidebar, or from search.",
		Try:  "The dashboard you're on shows what needs you today, such as open tickets and unpaid invoices.",
		Href: "/",
	}
	staffSearch = TourStep{
		Key:   "search",
		Title: "Search and shortcuts",
		Body: "Press Ctrl+K, or ⌘K on a Mac, anywhere to find a client, ticket, or invoice, jump to a page, or start something new. " +
			"Press ? to see every keyboard shortcut. Pin the pages you use most to the top of the sidebar.",
		Try: "Press Ctrl+K or ⌘K and type part of a client's name.",
	}
	staffSettings = TourStep{
		Key:   "settings",
		Title: "Settings",
		Body: "Your profile, password, two-step sign-in, and keyboard shortcuts live here, along with the business settings your role allows: " +
			"users and roles, branding and theme, email, and each module's options.",
		Href: "/settings",
	}
	staffDone = TourStep{
		Key:   "done",
		Title: "You're all set",
		Body:  "That's the tour. Take it again any time from Take the tour at the bottom of the sidebar, or search for it with Ctrl+K.",
	}

	portalWelcome = TourStep{
		Key:   "welcome",
		Title: "Welcome",
		Body: "This is your client portal. Home shows what's open with us right now and what changed " +
			"recently. This short tour shows you around; it takes about a minute.",
		Href: "/portal",
	}
	portalSettings = TourStep{
		Key:   "settings",
		Title: "Your settings",
		Body:  "Change your name, email address, and password here, and turn on two-step sign-in to keep your account safe.",
		Href:  "/settings",
	}
	portalDone = TourStep{
		Key:   "done",
		Title: "That's the tour",
		Body:  "You can take it again any time from Take the tour at the bottom of the menu.",
	}
)
