// Package tools describes the actions Tradehall offers to AI agents and MCP clients.
//
// Core and every module contribute tools through their Tools method. The same list backs the MCP
// endpoint, which lets an assistant like Claude work in Tradehall as the signed-in staff member,
// and the built-in agents, which work as their own staff account. A tool runs only for a user
// holding its permission, so an agent or connection can never do more than the person or role
// behind it.
package tools

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"

	"tradehall/core/models"
)

// Effect says whether a tool only reads, or changes something. Agents can be told to ask a person
// before running any tool that changes something.
type Effect string

const (
	Read  Effect = "read"
	Write Effect = "write"
)

type Tool struct {
	// Name is unique across Tradehall, prefixed with the module's ID, in snake_case (letters,
	// digits, and underscores) so every MCP client and the Claude API accept it.
	Name   string
	Module string
	Title  string
	// Description says what the tool does and when to use it, written for the model that calls it.
	Description string
	// Schema is a JSON Schema for the tool's arguments.
	Schema map[string]any
	// Permission is what a user needs to run the tool. Empty lets any staff member run it.
	Permission string
	Effect     Effect
	Run        func(ctx context.Context, call Invocation) (any, error)
}

// Summary is a tool's description as clients see it.
type Summary struct {
	Name        string `json:"name"`
	Module      string `json:"module"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Effect      Effect `json:"effect"`
}

func (t Tool) Summary() Summary {
	return Summary{Name: t.Name, Module: t.Module, Title: t.Title, Description: t.Description, Effect: t.Effect}
}

// Invocation is one call of a tool: who is calling, and with what.
type Invocation struct {
	User      *models.User
	Arguments jsontext.Value
}

// Input decodes the call's arguments into T, or returns an error the model can read and correct.
// numeric.Decimal fields accept numbers and strings, and date.Date fields accept 2026-12-31.
func Input[T any](call Invocation) (T, error) {
	var input T

	arguments := call.Arguments
	if len(arguments) == 0 || string(arguments) == "null" {
		arguments = jsontext.Value("{}")
	}

	if err := json.Unmarshal(arguments, &input); err != nil {
		return input, InvalidInput(err.Error())
	}

	return input, nil
}

// Kind is how a tool failed. Every kind reaches the caller as a tool error rather than a protocol
// error, so a model can adjust and try again.
type Kind string

const (
	KindUnknownTool  Kind = "unknown_tool"
	KindInvalidInput Kind = "invalid_input"
	KindDenied       Kind = "denied"
	KindNotFound     Kind = "not_found"
	KindFailed       Kind = "failed"
)

type Error struct {
	Kind    Kind
	Message string
}

func (e *Error) Error() string {
	switch e.Kind {
	case KindUnknownTool:
		return fmt.Sprintf("There is no tool named %s.", e.Message)
	case KindInvalidInput:
		return "The arguments are invalid: " + e.Message
	default:
		return e.Message
	}
}

func UnknownTool(name string) error     { return &Error{Kind: KindUnknownTool, Message: name} }
func InvalidInput(message string) error { return &Error{Kind: KindInvalidInput, Message: message} }
func Denied(message string) error       { return &Error{Kind: KindDenied, Message: message} }

// NotFound reports that no record of the kind matches the ID the model sent.
func NotFound(what string) error {
	return &Error{Kind: KindNotFound, Message: fmt.Sprintf("No %s matches that ID.", what)}
}

// KindOf returns how err failed, treating any error a tool didn't classify as a failure.
func KindOf(err error) Kind {
	if toolErr, ok := errors.AsType[*Error](err); ok {
		return toolErr.Kind
	}

	return KindFailed
}

// ClientIDSchema is the schema of a tool that takes only a client's ID.
func ClientIDSchema() map[string]any {
	return map[string]any{
		"type":       "object",
		"properties": map[string]any{"client_id": map[string]any{"type": "integer"}},
		"required":   []string{"client_id"},
	}
}

// Renamed maps tool names from before 0.2.0 to their names now, so migrations can update the
// tools saved on agents and the names automation scripts call. Every tool is named
// <module>_<verb> for the module's own record, or <module>_<verb>_<noun> for another one.
var Renamed = map[string]string{
	"contracts_draft_contract": "contracts_draft",
	"contracts_get_contract":   "contracts_get",
	"contracts_list_contracts": "contracts_list",
	"contracts_send_contract":  "contracts_send",
	"proposals_draft_proposal": "proposals_draft",
	"proposals_get_proposal":   "proposals_get",
	"proposals_list_proposals": "proposals_list",
	"proposals_send_proposal":  "proposals_send",
	"forms_list_forms":         "forms_list",
}

// File is a picture or PDF a tool hands the model to look at, such as a screenshot on a ticket.
type File struct {
	Name string `json:"name"`
	// ContentType is image/jpeg, image/png, image/gif, image/webp, or application/pdf, the types
	// the Claude API and MCP clients take.
	ContentType string `json:"content_type"`
	// URI names the file for MCP clients, which need one for a PDF.
	URI  string `json:"uri"`
	Data []byte `json:"data"`
}

// WithFiles is a tool's result plus files for the model to see. It encodes as Result alone, so
// automation scripts and anything else reading the JSON get the result without the bytes.
type WithFiles struct {
	Result any
	Files  []File
}

func (w WithFiles) MarshalJSON() ([]byte, error) { return json.Marshal(w.Result) }

// FilesOf returns the files a tool's result hands the model, if any.
func FilesOf(result any) []File {
	if w, ok := result.(WithFiles); ok {
		return w.Files
	}

	return nil
}
