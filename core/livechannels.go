package core

import (
	"tradehall/core/live"
	"tradehall/core/models"
)

// LiveSource is a module with channels open pages may follow for live updates. It's optional:
// modules with nothing that changes on its own leave it out.
type LiveSource interface {
	LiveChannels() []live.Channel
}

// LiveChannels are every installed module's live channels.
func (r *Registry) LiveChannels() []live.Channel {
	channels := []live.Channel{}
	for _, module := range r.modules {
		if source, ok := module.(LiveSource); ok {
			channels = append(channels, source.LiveChannels()...)
		}
	}

	return channels
}

// LiveNavigation is a module whose sidebar badges count things that change on their own, such as
// texts waiting to be read. The sidebar reloads when one of these arrives.
type LiveNavigation interface {
	LiveNavigation(user *models.User) []live.Follow
}

// NavigationFollows are what the user's sidebar reloads for.
func (r *Registry) NavigationFollows(user *models.User) []live.Follow {
	follows := []live.Follow{}
	for _, module := range r.modules {
		if source, ok := module.(LiveNavigation); ok {
			follows = append(follows, source.LiveNavigation(user)...)
		}
	}

	return follows
}
