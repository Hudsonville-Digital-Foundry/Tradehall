package contracts

import (
	"bytes"
	"html/template"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// Goldmark leaves raw HTML out and drops javascript: links unless told otherwise, so staff-written
// Markdown is safe to show to clients as it is.
var markdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough))

// HTML renders Markdown written by staff, such as a contract's or proposal's body.
func HTML(source string) template.HTML {
	var out bytes.Buffer
	if err := markdown.Convert([]byte(source), &out); err != nil {
		return template.HTML(template.HTMLEscapeString(source))
	}

	return template.HTML(out.String()) //nolint:gosec // goldmark escapes raw HTML in safe mode
}
