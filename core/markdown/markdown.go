// Package markdown turns Markdown that staff or agents wrote into HTML that is safe to show to
// anyone.
package markdown

import (
	"bytes"
	"html/template"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// Goldmark leaves raw HTML out and drops javascript: links unless told otherwise, so Markdown from
// staff or an agent is safe to show as it is.
var renderer = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Linkify))

// HTML renders Markdown, such as a contract's body or an agent's answer.
func HTML(source string) template.HTML {
	var out bytes.Buffer
	if err := renderer.Convert([]byte(source), &out); err != nil {
		return template.HTML(template.HTMLEscapeString(source))
	}

	return template.HTML(out.String()) //nolint:gosec // goldmark escapes raw HTML in safe mode
}
