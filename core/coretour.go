package core

import (
	"context"
	"slices"
	"strings"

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
	// Pages are the stops a sidebar group's step folds together, each with its first sentence.
	Pages []TourPage `json:"pages,omitzero"`
}

// TourPage is one page on a group's step of the staff tour.
type TourPage struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Href  string `json:"href"`
}

// TourFor returns the welcome tour for the user: core's welcome, then search, settings, and a
// closing step around the pages in their sidebar that offer a stop. Staff get one stop for each
// sidebar group, which lists its pages, so the tour stays short however many modules are on;
// client contacts get a stop for each portal page.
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
	pages, err = permitted(ctx, user, pages, func(step TourStep) string { return step.Permission })
	if err != nil {
		return nil, err
	}
	if user.IsStaff() {
		pages = byGroup(pages, navigation)
	}

	return permitted(ctx, user, append(append(first, pages...), last...), func(step TourStep) string { return step.Permission })
}

// byGroup folds the page steps into one step per sidebar group. A group with a single page keeps
// that page's own step.
func byGroup(pages []TourStep, navigation []NavItem) []TourStep {
	groupOf := func(href string) NavGroup {
		for _, item := range navigation {
			if item.Href == href {
				return item.Group
			}
		}
		return ""
	}
	steps := []TourStep{}
	var currentGroup NavGroup
	for _, page := range pages {
		group := groupOf(page.Href)
		if len(steps) == 0 || group != currentGroup || group == "" {
			steps = append(steps, TourStep{
				Key:   "group." + strings.ToLower(string(group)),
				Title: string(group),
				Body:  groupIntros[group],
				Href:  page.Href,
			})
			currentGroup = group
		}
		last := &steps[len(steps)-1]
		last.Pages = append(last.Pages, TourPage{Title: page.Title, Body: firstSentence(page.Body), Href: page.Href})
	}
	for i, step := range steps {
		if len(step.Pages) == 1 {
			for _, page := range pages {
				if page.Href == step.Pages[0].Href {
					steps[i] = page
				}
			}
		}
	}

	return steps
}

var groupIntros = map[NavGroup]string{
	NavWork:       "The day-to-day: your clients and the work you do for them.",
	NavServices:   "What you look after for clients: their websites, domains, accounts, and equipment.",
	NavSales:      "Winning and billing work, from the first lead to the paid invoice.",
	NavAutomation: "Work Tradehall can do for you, with your approval where it matters.",
	NavAdmin:      "Running your own business and this installation.",
}

func firstSentence(text string) string {
	if at := strings.Index(text, ". "); at >= 0 {
		return text[:at+1]
	}
	return text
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
		Body: "This short tour stops at each part of the sidebar and takes about a minute. " +
			"You can close it whenever you like and pick it up later from Take the tour at the bottom of the sidebar, or from search.",
		Try:  "The dashboard shows what needs you today, such as open tickets and unpaid invoices. Arrange it to suit you.",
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
