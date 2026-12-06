package agents

import (
	"encoding/json/jsontext"
	"html/template"

	"tradehall/core/markdown"
)

// Step is one thing an agent did in a run, as the run page shows it: what it said, a tool it used,
// or what a tool gave back.
type Step struct {
	Type    string         `json:"type"`
	HTML    template.HTML  `json:"html,omitempty"`
	Name    string         `json:"name,omitempty"`
	Input   jsontext.Value `json:"input,omitempty"`
	Content jsontext.Value `json:"content,omitempty"`
	IsError bool           `json:"is_error,omitempty"`
}

type transcriptBlock struct {
	Type    string         `json:"type"`
	Text    string         `json:"text"`
	Name    string         `json:"name"`
	Input   jsontext.Value `json:"input"`
	Content jsontext.Value `json:"content"`
	IsError bool           `json:"is_error"`
}

// Steps is what the agent did after being given its task, with its words rendered from Markdown.
// Its final answer is left out when it is the run's output, which the page shows on its own.
func (run *AgentRun) Steps() []Step {
	steps := []Step{}
	if len(run.Transcript.V) < 2 {
		return steps
	}

	for _, raw := range run.Transcript.V[1:] {
		var message struct {
			Content jsontext.Value `json:"content"`
		}
		if jsonUnmarshal(raw, &message) != nil {
			continue
		}

		var blocks []transcriptBlock
		var text string
		if jsonUnmarshal(message.Content, &text) == nil {
			blocks = []transcriptBlock{{Type: "text", Text: text}}
		} else if jsonUnmarshal(message.Content, &blocks) != nil {
			continue
		}

		for _, block := range blocks {
			switch block.Type {
			case "text":
				if block.Text != "" {
					steps = append(steps, Step{Type: "text", HTML: markdown.HTML(block.Text)})
				}
			case "tool_use":
				steps = append(steps, Step{Type: "tool_use", Name: block.Name, Input: block.Input})
			case "tool_result":
				steps = append(steps, Step{Type: "tool_result", Content: block.Content, IsError: block.IsError})
			}
		}
	}

	if run.Output != nil && len(steps) > 0 {
		last := steps[len(steps)-1]
		if last.Type == "text" && last.HTML == markdown.HTML(*run.Output) {
			steps = steps[:len(steps)-1]
		}
	}

	return steps
}

// OutputHTML is the agent's final answer rendered from Markdown.
func (run *AgentRun) OutputHTML() *template.HTML {
	if run.Output == nil {
		return nil
	}
	html := markdown.HTML(*run.Output)

	return &html
}
