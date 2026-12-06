package forms

import (
	"context"
	"fmt"
	"html/template"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"

	"tradehall/core/fields"
	"tradehall/core/markdown"
)

// Type is a question's kind of answer. Every custom field type but user is offered, plus email
// and file uploads.
type Type string

const (
	Text        Type = "text"
	LongText    Type = "long_text"
	Number      Type = "number"
	Date        Type = "date"
	Select      Type = "select"
	MultiSelect Type = "multi_select"
	Checkbox    Type = "checkbox"
	URL         Type = "url"
	Email       Type = "email"
	File        Type = "file"
	// Table is answered with rows under the question's columns, such as one row per staff member.
	Table Type = "table"
	// Section is a heading with intro text between questions. It takes no answer.
	Section Type = "section"
)

var Types = []Type{Text, LongText, Number, Date, Select, MultiSelect, Checkbox, URL, Email, File, Table, Section}

const (
	maxRows      = 100
	maxCellChars = 2000
)

const (
	maxQuestions = 200
	// maxFilesPerQuestion and maxFileKB bound one file question's uploads.
	maxFilesPerQuestion = 10
	maxFileKB           = 25 * 1024
)

// Question is one question on a form.
type Question struct {
	// Key names the answer in payloads and tools. It stays the same when the label changes.
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  Type   `json:"type"`
	// Options are a select's choices, or a table's columns.
	Options []string `json:"options"`
	// Rows are a table's starting rows, cell by cell, which the client can fill in and add to.
	Rows [][]string `json:"rows"`
	// Help is a hint under the question, or a section's text. It may use Markdown.
	Help     string `json:"help"`
	Required bool   `json:"required"`
	// MapsTo copies the answer into a field once the form is submitted: "client.custom.<key>" for
	// a client custom field, "record.custom.<key>" for a custom field on the attached record, or
	// "record.<field>" for one of the record's own fields, such as "record.name" on a project.
	MapsTo string `json:"maps_to"`
	// HelpHTML is Help rendered from Markdown for pages. It isn't stored.
	HelpHTML template.HTML `json:"help_html,omitzero"`
}

// rendered gives each question its help as HTML, for the pages that show a form.
func rendered(questions []Question) []Question {
	shown := slices.Clone(questions)
	for i := range shown {
		if shown[i].Help != "" {
			shown[i].HelpHTML = markdown.HTML(shown[i].Help)
		}
	}

	return shown
}

var keyPattern = regexp.MustCompile(`[^a-z0-9]+`)

// keyFor makes a question key from its label, unique among taken.
func keyFor(label string, taken []string) string {
	base := strings.Trim(keyPattern.ReplaceAllString(strings.ToLower(label), "_"), "_")
	if base == "" {
		base = "question"
	}
	// Long labels keep their first words, cut at a word break.
	for len(base) > 32 && strings.Contains(base, "_") {
		base = base[:strings.LastIndex(base, "_")]
	}
	if len(base) > 32 {
		base = base[:32]
	}
	key := base
	for n := 2; slices.Contains(taken, key); n++ {
		key = base + "_" + strconv.Itoa(n)
	}

	return key
}

// cleanQuestions checks a form's questions, keeps the keys of questions that had them, and gives
// new questions keys. Problems are keyed questions.<index>.<field>.
func cleanQuestions(questions []Question) ([]Question, map[string]string) {
	problems := map[string]string{}
	if len(questions) == 0 {
		problems["questions"] = "Add at least one question."
	}
	if len(questions) > maxQuestions {
		problems["questions"] = fmt.Sprintf("A form can have up to %d questions.", maxQuestions)
	}

	var taken []string
	for _, question := range questions {
		if question.Key != "" {
			taken = append(taken, question.Key)
		}
	}

	cleaned := make([]Question, 0, len(questions))
	seen := map[string]bool{}
	for i, question := range questions {
		at := fmt.Sprintf("questions.%d.", i)
		question.Label = strings.TrimSpace(question.Label)
		question.Help = strings.TrimSpace(question.Help)
		question.HelpHTML = ""
		if question.Label == "" {
			problems[at+"label"] = "Give the question a label."
		} else if len(question.Label) > 255 {
			problems[at+"label"] = "Keep the label under 255 characters."
		}
		if !slices.Contains(Types, question.Type) {
			problems[at+"type"] = "Choose a type."
		}

		if question.Key == "" || seen[question.Key] {
			question.Key = keyFor(question.Label, taken)
			taken = append(taken, question.Key)
		}
		seen[question.Key] = true

		options := []string{}
		for _, option := range question.Options {
			if option = strings.TrimSpace(option); option != "" && !slices.Contains(options, option) {
				options = append(options, option)
			}
		}
		question.Options = nil
		rows := question.Rows
		question.Rows = nil
		switch question.Type {
		case Select, MultiSelect:
			question.Options = options
			if len(options) == 0 {
				problems[at+"options"] = "List at least one choice."
			}
		case Table:
			question.Options = options
			if len(options) == 0 {
				problems[at+"options"] = "List at least one column."
			}
			question.Rows = cleanRows(rows, len(options))
			question.MapsTo = ""
		case File:
			question.MapsTo = ""
		case Section:
			question.MapsTo, question.Required = "", false
		}
		if len(question.Help) > 10000 {
			problems[at+"help"] = "Keep the text under 10,000 characters."
		}

		cleaned = append(cleaned, question)
	}

	return cleaned, problems
}

// cleanAnswer turns raw input into the answer kept for a question, or a problem to show the
// client. A nil answer with no problem means the question was left empty. File questions are
// answered with uploads instead.
func cleanAnswer(ctx context.Context, question Question, raw any) (any, string, error) {
	switch question.Type {
	case Section:
		return nil, "", nil
	case Table:
		rows, ok := toRows(raw)
		if !ok {
			return nil, question.Label + " must be a table of rows.", nil
		}
		if len(rows) > maxRows {
			return nil, fmt.Sprintf("%s can have up to %d rows.", question.Label, maxRows), nil
		}
		cleaned := cleanRows(rows, len(question.Options))
		for _, row := range cleaned {
			for _, cell := range row {
				if len([]rune(cell)) > maxCellChars {
					return nil, fmt.Sprintf("Keep each cell of %s under %d characters.", question.Label, maxCellChars), nil
				}
			}
		}
		if len(cleaned) == 0 {
			return nil, "", nil
		}

		return cleaned, "", nil
	}

	if question.Type == Email {
		text, _ := raw.(string)
		text = strings.TrimSpace(text)
		if text == "" {
			return nil, "", nil
		}
		address, err := mail.ParseAddress(text)
		if err != nil || address.Address != text || len(text) > 255 {
			return nil, question.Label + " must be an email address.", nil
		}

		return text, "", nil
	}

	return fields.Clean(ctx, fields.Field{
		Label:   question.Label,
		Type:    fields.Type(question.Type),
		Options: db.JSON[[]string]{V: question.Options},
	}, raw)
}

// cleanRows trims every cell, fits each row to the table's columns, and drops empty rows.
func cleanRows(rows [][]string, columns int) [][]string {
	cleaned := [][]string{}
	for _, row := range rows {
		fitted := make([]string, columns)
		filled := false
		for i := range min(len(row), columns) {
			fitted[i] = strings.TrimSpace(row[i])
			filled = filled || fitted[i] != ""
		}
		if filled {
			cleaned = append(cleaned, fitted)
		}
	}

	return cleaned
}

// toRows reads a table answer from JSON (a list of lists) or a form post (indexed keys).
func toRows(raw any) ([][]string, bool) {
	if raw == nil {
		return nil, true
	}
	var rows [][]string
	for _, item := range ordered(raw) {
		var row []string
		for _, cell := range ordered(item) {
			text, ok := cell.(string)
			if !ok && cell != nil {
				return nil, false
			}
			row = append(row, text)
		}
		rows = append(rows, row)
	}

	return rows, true
}

// ordered lists a JSON array, or a form post's map with numeric keys, in index order.
func ordered(raw any) []any {
	switch value := raw.(type) {
	case []any:
		return value
	case []string:
		list := make([]any, len(value))
		for i, text := range value {
			list[i] = text
		}
		return list
	case map[string]any:
		list := make([]any, 0, len(value))
		for i := range len(value) {
			item, ok := value[strconv.Itoa(i)]
			if !ok {
				break
			}
			list = append(list, item)
		}
		return list
	}

	return nil
}
