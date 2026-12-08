// Package markdown turns Markdown that staff, clients, or agents wrote into HTML that is safe to
// show to anyone.
package markdown

import (
	"bytes"
	"html/template"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
)

// Goldmark leaves raw HTML out and drops javascript: links unless told otherwise, so Markdown from
// anyone is safe to show as it is.
var (
	extensions = goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Linkify)
	documents  = goldmark.New(extensions)
	// People typing in a box expect a line break to stay one, as it did before notes were Markdown.
	notes = goldmark.New(extensions, goldmark.WithRendererOptions(html.WithHardWraps()))
)

// HTML renders a Markdown document, such as a contract's body, an agent's answer, or release notes.
func HTML(source string) template.HTML {
	return render(documents, source)
}

// Note renders text someone typed in a box, such as a client's notes, a ticket reply, or a chat
// message, keeping each line break.
func Note(source string) template.HTML {
	return render(notes, source)
}

// NoteOf renders optional text, and is empty when there is none.
func NoteOf(source *string) template.HTML {
	if source == nil {
		return ""
	}

	return Note(*source)
}

func render(markdown goldmark.Markdown, source string) template.HTML {
	var out bytes.Buffer
	if err := markdown.Convert([]byte(source), &out); err != nil {
		return template.HTML(template.HTMLEscapeString(source)) //nolint:gosec // escaped
	}

	return template.HTML(out.String()) //nolint:gosec // goldmark escapes raw HTML in safe mode
}
