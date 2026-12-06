// Package search finds records for the staff command palette (Ctrl+K or ⌘K).
//
// Core and each module add a Source through their Search method. A Source runs only for staff
// holding its permission, and a failing one is logged and left out.
package search

import (
	"context"
	"strings"

	"tradehall/core/models"
)

// Limit is the most results one source returns.
const Limit = 5

// Source finds one kind of record.
type Source struct {
	// Permission is what a user needs to see this source's results.
	Permission string
	Find       func(ctx context.Context, user *models.User, query string) ([]Result, error)
}

// Result is one record the palette offers.
type Result struct {
	// Kind names the record type, such as "Ticket", and groups results in the palette.
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Href   string `json:"href"`
}

// Pattern is query as a case-insensitive LIKE pattern that matches it anywhere.
func Pattern(query string) string {
	escaped := strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.TrimSpace(query))

	return "%" + escaped + "%"
}

// ClientName is the client's name, or an empty string before the relation loads.
func ClientName(client *models.Client) string {
	if client == nil {
		return ""
	}

	return client.Name
}
