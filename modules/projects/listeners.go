package projects

import (
	"context"
	"fmt"
	"html/template"

	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"tradehall/core/activity"
	"tradehall/core/branding"
	"tradehall/core/catalog"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/core/signals"
)

// MessageMail tells a client's contacts that staff posted on their project.
type MessageMail struct {
	Business string
	Project  string
	Author   string
	Body     string
	Files    int
	URL      string
}

// BodyHTML is the message rendered from Markdown for the email.
func (m MessageMail) BodyHTML() template.HTML {
	return markdown.Note(m.Body)
}

func (m MessageMail) Build() mail.Message {
	return mail.Message{
		Subject: fmt.Sprintf("New message on %s", m.Project),
		View:    "projects::mail.message",
		Data:    m,
	}
}

func (*Projects) Events() []catalog.Kind {
	project := map[string]any{"id": 14, "client_id": 7, "name": "Office network refresh", "status": "active"}
	task := map[string]any{"id": 31, "project_id": 14, "title": "Mount access points", "status": "doing", "assignee_id": 3, "due_on": "2026-12-12", "visible_to_client": true}
	author := map[string]any{"id": 12, "name": "Todd Becker", "email": "todd@becker.test", "staff": false}

	return []catalog.Kind{{
		Key:    "projects.comment_posted",
		Module: "projects",
		Label:  "Project comment posted",
		Description: "Someone posted on a project's discussion where the client can see it, with any files. " +
			"author.staff is false when the client posted. Internal notes don't fire it.",
		Example: map[string]any{
			"project": project, "author": author,
			"comment": map[string]any{"id": 51, "body": "Here's the floor plan for the second floor."},
			"files":   []map[string]any{{"id": 9, "name": "floor-plan.pdf", "content_type": "application/pdf", "size": 182044}},
		},
	}, {
		Key:         "projects.project_created",
		Module:      "projects",
		Label:       "Project created",
		Description: "Staff, an agent, or an intake form created a project.",
		Example:     map[string]any{"project": project},
	}, {
		Key:         "projects.task_added",
		Module:      "projects",
		Label:       "Project task added",
		Description: "A task was added to a project. task.visible_to_client is false for internal tasks.",
		Example:     map[string]any{"project": project, "task": task},
	}, {
		Key:         "projects.task_moved",
		Module:      "projects",
		Label:       "Project task moved",
		Description: "A task changed status. from and to are todo, doing, or done.",
		Example:     map[string]any{"project": project, "task": task, "from": "todo", "to": "doing"},
	}, {
		Key:         "projects.milestone_completed",
		Module:      "projects",
		Label:       "Project milestone completed",
		Description: "A milestone was marked complete. A milestone with an amount also went to billing.",
		Example: map[string]any{"project": project, "milestone": map[string]any{
			"id": 5, "project_id": 14, "name": "Wiring done", "amount": "1500.00", "due_on": "2026-12-20",
		}},
	}, {
		Key:         "projects.project_completed",
		Module:      "projects",
		Label:       "Project completed",
		Description: "A project's status changed to completed.",
		Example:     map[string]any{"project": map[string]any{"id": 14, "client_id": 7, "name": "Office network refresh", "status": "completed"}},
	}}
}

func (*Projects) Signals() []signals.Kind {
	return []signals.Kind{{Key: "projects.client_commented", Label: "A client posts on a project", Path: "/projects/{project_id}", Permission: viewProjects}}
}

func recordComment(ctx context.Context, e CommentPosted) error {
	if e.Comment.Internal {
		return nil
	}

	description := fmt.Sprintf("%s posted on %s", e.Author.Name, e.Project.Name)
	if len(e.Files) > 0 {
		description = fmt.Sprintf("%s shared %s on %s", e.Author.Name, plural(len(e.Files), "file"), e.Project.Name)
	}
	_, err := activity.Record(ctx, activity.Entry{
		ClientID:        e.Project.ClientID,
		UserID:          &e.Author.ID,
		Module:          "projects",
		Description:     description,
		URL:             projectPath(e.Project),
		VisibleToClient: e.Project.PortalVisible,
	})

	return err
}

func publishComment(ctx context.Context, e CommentPosted) error {
	if e.Comment.Internal {
		return nil
	}

	return catalog.Publish(ctx, "projects.comment_posted", &e.Project.ClientID, map[string]any{
		"project": e.Project,
		"author":  map[string]any{"id": e.Author.ID, "name": e.Author.Name, "email": e.Author.Email, "staff": e.Author.IsStaff()},
		"comment": map[string]any{"id": e.Comment.ID, "body": e.Comment.Body},
		"files":   e.Files,
	})
}

// signalComment tells agents a client posted. Staff and agent comments don't signal, so an agent
// never triggers itself.
func signalComment(ctx context.Context, e CommentPosted) error {
	if e.Author.IsStaff() {
		return nil
	}

	summary := fmt.Sprintf("%s posted on project \"%s\":\n\n%s", e.Author.Name, e.Project.Name, e.Comment.Body)
	if len(e.Files) > 0 {
		summary += fmt.Sprintf("\n\n(%s attached)", plural(len(e.Files), "file"))
	}

	return signals.Send(ctx, "projects.client_commented", &e.Project.ClientID, summary,
		map[string]any{"project_id": e.Project.ID, "comment_id": e.Comment.ID, "client_id": e.Project.ClientID},
	)
}

// emailClient tells the client's contacts about a staff message they can see.
func emailClient(ctx context.Context, e CommentPosted) error {
	if e.Comment.Internal || !e.Author.IsStaff() || !e.Project.PortalVisible {
		return nil
	}

	contacts, err := model.Query[models.User]().
		WhereEq("client_id", e.Project.ClientID).
		WhereNull("deactivated_at").
		Get(ctx)
	if err != nil || len(contacts) == 0 {
		return err
	}
	brand, err := branding.Current(ctx)
	if err != nil {
		return err
	}

	recipients := make([]mail.Recipient, 0, len(contacts))
	for _, contact := range contacts {
		recipients = append(recipients, contact.MailAddress())
	}

	return mail.To(recipients...).Queue(ctx, MessageMail{
		Business: brand.Name,
		Project:  e.Project.Name,
		Author:   e.Author.Name,
		Body:     e.Comment.Body,
		Files:    len(e.Files),
		URL:      urls.To(ctx, portalPath(e.Project)),
	})
}

func portalPath(project Project) string {
	return fmt.Sprintf("/portal/projects/%d", project.ID)
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", n, noun)
}
