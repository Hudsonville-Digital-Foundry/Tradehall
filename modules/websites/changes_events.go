package websites

import (
	"context"
	"fmt"
	"html/template"

	lmail "go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"tradehall/core/access"
	"tradehall/core/activity"
	"tradehall/core/catalog"
	"tradehall/core/markdown"
	"tradehall/core/models"
	"tradehall/core/signals"
)

// changePayload is a change request as automations and agents see it.
func changePayload(c ChangeRequest) map[string]any {
	row := map[string]any{
		"id": c.ID, "client_id": c.ClientID, "website_id": c.WebsiteID, "title": c.Title, "details": c.Details,
		"status": c.Status, "billing": c.Billing, "estimate_hours": c.Estimate, "hours_logged": c.HoursLogged,
		"quote_id": c.QuoteID, "preview_url": c.PreviewURL, "approved_at": c.ApprovedAt, "live_at": c.LiveAt,
		"path": changePath(c),
	}
	if c.Website != nil {
		row["website"] = map[string]any{"id": c.Website.ID, "name": c.Website.Name, "url": c.Website.URL}
	}

	return row
}

func byClient(user *models.User) bool {
	return user != nil && user.ClientID != nil
}

func publishChangeRequested(ctx context.Context, e ChangeRequested) error {
	return catalog.Publish(ctx, "websites.change_requested", &e.Change.ClientID, map[string]any{
		"change": changePayload(e.Change), "by_client": byClient(e.By),
	})
}

func publishChangeQuoted(ctx context.Context, e ChangeQuoted) error {
	return catalog.Publish(ctx, "websites.change_quoted", &e.Change.ClientID, map[string]any{
		"change": changePayload(e.Change), "quote": map[string]any{"id": e.Quote.ID, "number": e.Quote.Number, "total": e.Quote.Total},
	})
}

func publishChangeStarted(ctx context.Context, e ChangeStarted) error {
	return catalog.Publish(ctx, "websites.change_started", &e.Change.ClientID, map[string]any{"change": changePayload(e.Change)})
}

func publishPreviewShared(ctx context.Context, e PreviewShared) error {
	return catalog.Publish(ctx, "websites.preview_shared", &e.Change.ClientID, map[string]any{"change": changePayload(e.Change), "note": e.Note})
}

func publishChangeApproved(ctx context.Context, e ChangeApproved) error {
	return catalog.Publish(ctx, "websites.change_approved", &e.Change.ClientID, map[string]any{"change": changePayload(e.Change), "note": e.Note})
}

func publishRevisionsRequested(ctx context.Context, e RevisionsRequested) error {
	return catalog.Publish(ctx, "websites.revisions_requested", &e.Change.ClientID, map[string]any{"change": changePayload(e.Change), "body": e.Body})
}

func publishChangeLive(ctx context.Context, e ChangeLive) error {
	return catalog.Publish(ctx, "websites.change_published", &e.Change.ClientID, map[string]any{"change": changePayload(e.Change), "note": e.Note})
}

func publishChangeCommented(ctx context.Context, e ChangeCommented) error {
	return catalog.Publish(ctx, "websites.change_commented", &e.Change.ClientID, map[string]any{
		"change": changePayload(e.Change), "body": e.Entry.Body, "internal": e.Entry.Internal, "by_client": byClient(e.By),
	})
}

func publishChangeCancelled(ctx context.Context, e ChangeCancelled) error {
	return catalog.Publish(ctx, "websites.change_cancelled", &e.Change.ClientID, map[string]any{
		"change": changePayload(e.Change), "reason": e.Reason, "by_client": byClient(e.By),
	})
}

func signalChangeRequested(ctx context.Context, e ChangeRequested) error {
	if !byClient(e.By) {
		return nil
	}
	summary := fmt.Sprintf("%s asked for a change to %s: %q. %s", e.By.Name, websiteName(e.Change), e.Change.Title, e.Change.Details)

	return signals.Send(ctx, "websites.change_requested", &e.Change.ClientID, summary, map[string]any{"change_id": e.Change.ID})
}

func signalChangeApproved(ctx context.Context, e ChangeApproved) error {
	if !byClient(e.By) {
		return nil
	}
	summary := fmt.Sprintf("%s approved the preview of %q on %s, so it's ready to go live.", e.By.Name, e.Change.Title, websiteName(e.Change))

	return signals.Send(ctx, "websites.change_approved", &e.Change.ClientID, summary, map[string]any{"change_id": e.Change.ID})
}

func signalRevisionsRequested(ctx context.Context, e RevisionsRequested) error {
	if !byClient(e.By) {
		return nil
	}
	summary := fmt.Sprintf("%s asked for revisions to %q on %s: %s", e.By.Name, e.Change.Title, websiteName(e.Change), e.Body)

	return signals.Send(ctx, "websites.revisions_requested", &e.Change.ClientID, summary, map[string]any{"change_id": e.Change.ID})
}

func recordChangeRequested(ctx context.Context, e ChangeRequested) error {
	return recordChange(ctx, e.Change, e.By, "Asked for a website change: "+e.Change.Title)
}

func recordChangeApproved(ctx context.Context, e ChangeApproved) error {
	return recordChange(ctx, e.Change, e.By, "Approved the website change "+e.Change.Title)
}

func recordChangeLive(ctx context.Context, e ChangeLive) error {
	return recordChange(ctx, e.Change, nil, "Website change is live: "+e.Change.Title)
}

func recordChange(ctx context.Context, change ChangeRequest, by *models.User, description string) error {
	_, err := activity.Record(ctx, activity.Entry{
		ClientID: change.ClientID, UserID: userID(by), Module: "websites", Description: description,
		URL: changePath(change), VisibleToClient: true,
	})

	return err
}

// ChangeMail tells staff or the client what happened on a website change request.
type ChangeMail struct {
	Subject  string
	Headline string
	Detail   string
	Body     string
	Label    string
	URL      string
}

func (m ChangeMail) Build() lmail.Message {
	return lmail.Message{Subject: m.Subject, View: "websites::mail.change", Data: m}
}

// BodyHTML is the comment or note rendered from Markdown.
func (m ChangeMail) BodyHTML() template.HTML {
	return markdown.Note(m.Body)
}

func mailRequested(ctx context.Context, e ChangeRequested) error {
	if !byClient(e.By) {
		return nil
	}

	return mailStaff(ctx, e.Change, e.By, ChangeMail{
		Subject:  "Website change request: " + e.Change.Title,
		Headline: e.By.Name + " asked for a change to " + websiteName(e.Change),
		Detail:   e.Change.Title, Body: e.Change.Details, Label: "Pick it up",
	})
}

func mailApproved(ctx context.Context, e ChangeApproved) error {
	return mailStaff(ctx, e.Change, e.By, ChangeMail{
		Subject:  "Approved: " + e.Change.Title,
		Headline: e.Change.Title + " is approved",
		Detail:   "The client signed off on the preview, so it's ready to go live on " + websiteName(e.Change) + ".",
		Body:     deref(e.Note), Label: "Open the change",
	})
}

func mailRevisions(ctx context.Context, e RevisionsRequested) error {
	return mailStaff(ctx, e.Change, e.By, ChangeMail{
		Subject:  "Revisions requested: " + e.Change.Title,
		Headline: "The client wants changes to the preview",
		Detail:   e.Change.Title + " on " + websiteName(e.Change),
		Body:     e.Body, Label: "Open the change",
	})
}

func mailCancelled(ctx context.Context, e ChangeCancelled) error {
	if !byClient(e.By) {
		return nil
	}

	subject, headline := "Change request cancelled: "+e.Change.Title, e.By.Name+" called off a website change"
	if e.Change.Status == QuoteDeclined {
		subject, headline = "Quote declined: "+e.Change.Title, e.By.Name+" declined the quote for a website change"
	}

	return mailStaff(ctx, e.Change, e.By, ChangeMail{
		Subject:  subject,
		Headline: headline,
		Detail:   e.Change.Title + " on " + websiteName(e.Change),
		Body:     deref(e.Reason), Label: "Open the change",
	})
}

// mailComment sends a client's comment to staff, and a staff comment the client may see to the client.
func mailComment(ctx context.Context, e ChangeCommented) error {
	if byClient(e.By) {
		return mailStaff(ctx, e.Change, e.By, ChangeMail{
			Subject:  "New comment on " + e.Change.Title,
			Headline: e.By.Name + " commented on a website change",
			Detail:   e.Change.Title + " on " + websiteName(e.Change),
			Body:     deref(e.Entry.Body), Label: "Reply",
		})
	}
	if e.Entry.Internal {
		return nil
	}

	return mailClient(ctx, e.Change, ChangeMail{
		Subject:  "New comment on your website change",
		Headline: "We commented on your change request",
		Detail:   e.Change.Title + " on " + websiteName(e.Change),
		Body:     deref(e.Entry.Body), Label: "View and reply",
	})
}

func mailPreview(ctx context.Context, e PreviewShared) error {
	return mailClient(ctx, e.Change, ChangeMail{
		Subject:  "Ready for your review: " + e.Change.Title,
		Headline: "Your website change is ready to review",
		Detail: "Have a look at the preview of " + e.Change.Title + ". Nothing changes on " + websiteName(e.Change) +
			" until you approve it, and you can ask for changes instead.",
		Body: deref(e.Note), Label: "Review the preview",
	})
}

func mailLive(ctx context.Context, e ChangeLive) error {
	return mailClient(ctx, e.Change, ChangeMail{
		Subject:  "Live: " + e.Change.Title,
		Headline: "Your website change is live",
		Detail:   e.Change.Title + " is now live on " + websiteName(e.Change) + ".",
		Body:     deref(e.Note), Label: "See the details",
	})
}

func mailClient(ctx context.Context, change ChangeRequest, mail ChangeMail) error {
	recipients, err := models.Recipients(ctx, change.ClientID)
	if err != nil || len(recipients) == 0 {
		return err
	}
	mail.URL = urls.To(ctx, portalChangePath(change))

	return lmail.To(recipients...).Queue(ctx, mail)
}

// mailStaff emails the staff who work on the change's client, leaving out whoever did it.
func mailStaff(ctx context.Context, change ChangeRequest, by *models.User, mail ChangeMail) error {
	staff, err := model.Query[models.User]().WhereNull("client_id").WhereNull("deactivated_at").OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}
	recipients := []lmail.Recipient{}
	for _, person := range staff {
		if person.IsServiceAccount() || (by != nil && by.ID == person.ID) {
			continue
		}
		allowed, err := access.Allows(ctx, &person, ChangesPermission, changeRecord(change))
		if err != nil {
			return err
		}
		if allowed {
			recipients = append(recipients, person.MailAddress())
		}
	}
	if len(recipients) == 0 {
		return nil
	}
	mail.URL = urls.To(ctx, changePath(change))

	return lmail.To(recipients...).Queue(ctx, mail)
}

func websiteName(change ChangeRequest) string {
	if change.Website != nil {
		return change.Website.Name
	}

	return "the website"
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
