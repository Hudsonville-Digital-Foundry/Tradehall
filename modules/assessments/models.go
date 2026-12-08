package assessments

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"tradehall/core/activity"
	"tradehall/core/catalog"
	"tradehall/core/models"
	"tradehall/modules/leads"
)

// Kind is what an item asks for.
type Kind string

const (
	KindCheck  Kind = "check"
	KindText   Kind = "text"
	KindNumber Kind = "number"
)

var kinds = []Kind{KindCheck, KindText, KindNumber}

// Risk rates a finding.
type Risk string

const (
	Low      Risk = "low"
	Medium   Risk = "medium"
	High     Risk = "high"
	Critical Risk = "critical"
)

var risks = []Risk{Critical, High, Medium, Low}

func (r Risk) rank() int {
	return len(risks) - slices.Index(risks, r)
}

// Answers to a check item. No and unsure become findings.
const (
	Yes    = "yes"
	No     = "no"
	Unsure = "unsure"
	NA     = "na"
)

var checkAnswers = []string{Yes, No, Unsure, NA}

// Section groups a checklist's items, such as "Backups".
type Section struct {
	Title string `json:"title"`
	Items []Item `json:"items"`
}

// Item is one question on a checklist. A check item that fails becomes a finding with the item's
// risk and words, which the tech can change for this client.
type Item struct {
	Key    string `json:"key"`
	Prompt string `json:"prompt"`
	// Help tells the tech what to look at. Clients never see it.
	Help string `json:"help"`
	Kind Kind   `json:"kind"`
	Risk Risk   `json:"risk,omitempty"`
	// Insurance marks what cyber insurance applications ask about.
	Insurance      bool   `json:"insurance,omitempty"`
	Finding        string `json:"finding,omitempty"`
	Recommendation string `json:"recommendation,omitempty"`
}

// Template is a checklist to run a checkup from.
type Template struct {
	ID          int64              `json:"id"`
	Name        string             `json:"name"`
	Description *string            `json:"description"`
	Sections    db.JSON[[]Section] `json:"sections"`
	Active      bool               `json:"active" db:",default"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
}

func (Template) TableName() string { return "checklist_templates" }

func (t Template) ItemCount() int {
	return itemCount(t.Sections.V)
}

func itemCount(sections []Section) int {
	n := 0
	for _, section := range sections {
		n += len(section.Items)
	}

	return n
}

type Status string

const (
	InProgress Status = "in_progress"
	Completed  Status = "completed"
)

// Assessment is one checkup at a lead's or client's business. It keeps its own copy of the
// checklist, so editing a template never changes a checkup already started.
type Assessment struct {
	ID          int64              `json:"id"`
	TemplateID  *int64             `json:"template_id"`
	Name        string             `json:"name"`
	LeadID      *int64             `json:"lead_id"`
	ClientID    *int64             `json:"client_id"`
	Company     string             `json:"company"`
	UserID      *int64             `json:"user_id"`
	PerformedOn date.Date          `json:"performed_on"`
	Status      Status             `json:"status" db:",default"`
	Sections    db.JSON[[]Section] `json:"sections"`
	Summary     *string            `json:"summary"`
	CompletedAt *time.Time         `json:"completed_at"`
	// SharedAt is when the report went into the client's portal.
	SharedAt *time.Time `json:"shared_at"`
	// ProposalID, PlanID, and PlanQuantity are the proposal written from the checkup and the plan
	// it offers, which starts as an agreement when the client accepts.
	ProposalID   *int64    `json:"proposal_id"`
	PlanID       *int64    `json:"plan_id"`
	PlanQuantity *int      `json:"plan_quantity"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	User *models.User `json:"user,omitzero" model:"belongs_to"`
}

func (a Assessment) item(key string) (Item, bool) {
	for _, section := range a.Sections.V {
		for _, item := range section.Items {
			if item.Key == key {
				return item, true
			}
		}
	}

	return Item{}, false
}

// Answer is what the tech recorded for one item. Risk is set when the answer is a finding.
type Answer struct {
	ID           int64     `json:"id"`
	AssessmentID int64     `json:"assessment_id"`
	ItemKey      string    `json:"item_key"`
	Value        *string   `json:"value"`
	Note         *string   `json:"note"`
	Risk         *Risk     `json:"risk"`
	Finding      *string   `json:"finding"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (Answer) TableName() string { return "assessment_answers" }

// Photo is a picture taken during a checkup, on an item or the checkup as a whole.
type Photo struct {
	ID           int64     `json:"id"`
	AssessmentID int64     `json:"assessment_id"`
	ItemKey      *string   `json:"item_key"`
	Caption      *string   `json:"caption"`
	Name         string    `json:"name"`
	ContentType  string    `json:"content_type"`
	Size         int64     `json:"size"`
	Path         string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (Photo) TableName() string { return "assessment_photos" }

func createAssessmentsTables(ctx context.Context) error {
	err := schema.Create(ctx, "checklist_templates", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.Text("description").Nullable()
		table.JSON("sections").Default("[]")
		table.Boolean("active").Default(true)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "assessments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("template_id").Nullable().References("checklist_templates").NullOnDelete()
		table.String("name")
		table.ForeignID("lead_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("client_id").Nullable().Constrained().CascadeOnDelete()
		table.String("company")
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.Date("performed_on")
		table.String("status").Default("in_progress")
		table.JSON("sections").Default("[]")
		table.Text("summary").Nullable()
		table.Timestamp("completed_at").Nullable()
		table.Timestamps()

		table.Index("status", "performed_on")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "assessment_answers", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("assessment_id").Constrained().CascadeOnDelete()
		table.String("item_key")
		table.Text("value").Nullable()
		table.Text("note").Nullable()
		table.String("risk").Nullable()
		table.Text("finding").Nullable()
		table.Timestamps()

		table.Unique("assessment_id", "item_key")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "assessment_photos", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("assessment_id").Constrained().CascadeOnDelete()
		table.String("item_key").Nullable()
		table.String("caption").Nullable()
		table.String("name")
		table.String("content_type")
		table.BigInteger("size")
		table.String("path")
		table.Timestamps()
	})
}

func seedTechCheckup(ctx context.Context) error {
	description := "A walk through the network, computers, accounts, email, and backups, with the questions cyber insurers ask."

	return model.Create(ctx, &Template{
		Name: "Tech Checkup", Description: &description, Sections: db.JSON[[]Section]{V: defaultSections()}, Active: true,
	})
}

// Subject is who a checkup is for: a lead, a client, or both once a lead becomes a client.
type Subject struct {
	LeadID   *int64
	ClientID *int64
	Company  string
}

// ErrNoSubject is returned when a checkup names neither a lead nor a client.
var ErrNoSubject = errors.New("a checkup needs a lead or a client")

// Start begins a checkup from a template on the given day.
func Start(ctx context.Context, template Template, subject Subject, on date.Date, by *models.User) (Assessment, error) {
	if subject.LeadID == nil && subject.ClientID == nil {
		return Assessment{}, ErrNoSubject
	}
	assessment := Assessment{
		TemplateID: &template.ID, Name: template.Name, LeadID: subject.LeadID, ClientID: subject.ClientID,
		Company: subject.Company, PerformedOn: on, Status: InProgress, Sections: template.Sections,
	}
	if by != nil {
		assessment.UserID = &by.ID
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &assessment); err != nil {
			return err
		}
		if assessment.ClientID != nil {
			if err := record(ctx, assessment, by, "Started a "+assessment.Name+"."); err != nil {
				return err
			}
		}

		return catalog.Publish(ctx, "assessments.assessment_started", assessment.ClientID, map[string]any{"assessment": brief(assessment)})
	})

	return assessment, err
}

// Response is what the tech records for an item.
type Response struct {
	Value   *string
	Note    *string
	Risk    *Risk
	Finding *string
}

// ErrUnknownItem is returned for an item key the checkup doesn't have.
var ErrUnknownItem = errors.New("the checkup has no such item")

// Record saves an answer. A failing check item becomes a finding at the item's risk unless the
// response sets one; a passing one stops being a finding.
func Record(ctx context.Context, assessment Assessment, key string, response Response) (Answer, error) {
	item, ok := assessment.item(key)
	if !ok {
		return Answer{}, ErrUnknownItem
	}
	existing, err := model.Query[Answer]().WhereEq("assessment_id", assessment.ID).WhereEq("item_key", key).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return existing, err
	}
	found := err == nil

	value, note, risk, finding := response.Value, response.Note, response.Risk, response.Finding
	if found {
		if value == nil {
			value = existing.Value
		}
		if note == nil {
			note = existing.Note
		}
		if finding == nil {
			finding = existing.Finding
		}
	}
	value, note, finding = blankToNil(value), blankToNil(note), blankToNil(finding)

	if item.Kind == KindCheck {
		failing := value != nil && (*value == No || *value == Unsure)
		switch {
		case !failing:
			risk = nil
		case risk == nil && found && existing.Risk != nil && response.Value == nil:
			risk = existing.Risk
		case risk == nil && item.Risk != "":
			r := item.Risk
			risk = &r
		}
	}

	values := db.Values{"value": value, "note": note, "risk": risk, "finding": finding}
	if found {
		err = model.Update(ctx, &existing, values)
		return existing, err
	}
	answer := Answer{AssessmentID: assessment.ID, ItemKey: key, Value: value, Note: note, Risk: risk, Finding: finding}
	err = model.Create(ctx, &answer)

	return answer, err
}

func blankToNil(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	trimmed := strings.TrimSpace(*s)

	return &trimmed
}

// Finding is a risk the checkup turned up, in the words the client will read.
type Finding struct {
	ItemKey        string `json:"item_key"`
	Section        string `json:"section"`
	Prompt         string `json:"prompt"`
	Risk           Risk   `json:"risk"`
	Insurance      bool   `json:"insurance"`
	Finding        string `json:"finding"`
	Recommendation string `json:"recommendation"`
	Note           string `json:"note"`
}

// Findings lists the checkup's findings, worst first, in checklist order within a risk.
func Findings(assessment Assessment, answers []Answer) []Finding {
	byKey := map[string]Answer{}
	for _, answer := range answers {
		byKey[answer.ItemKey] = answer
	}
	found := []Finding{}
	for _, section := range assessment.Sections.V {
		for _, item := range section.Items {
			answer, ok := byKey[item.Key]
			if !ok || answer.Risk == nil {
				continue
			}
			finding := Finding{
				ItemKey: item.Key, Section: section.Title, Prompt: item.Prompt, Risk: *answer.Risk,
				Insurance: item.Insurance, Finding: item.Finding, Recommendation: item.Recommendation,
			}
			if answer.Finding != nil {
				finding.Finding = *answer.Finding
			}
			if answer.Note != nil {
				finding.Note = *answer.Note
			}
			found = append(found, finding)
		}
	}
	slices.SortStableFunc(found, func(a, b Finding) int { return b.Risk.rank() - a.Risk.rank() })

	return found
}

// Progress counts the items answered out of the checklist.
func Progress(assessment Assessment, answers []Answer) (int, int) {
	answered := 0
	for _, answer := range answers {
		if answer.Value != nil {
			if _, ok := assessment.item(answer.ItemKey); ok {
				answered++
			}
		}
	}

	return answered, itemCount(assessment.Sections.V)
}

// Complete marks the checkup done and moves its lead to Checkup done.
func Complete(ctx context.Context, assessment *Assessment, summary *string, by *models.User) error {
	answers, err := model.Query[Answer]().WhereEq("assessment_id", assessment.ID).Get(ctx)
	if err != nil {
		return err
	}
	findings := Findings(*assessment, answers)

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, assessment, db.Values{"status": Completed, "completed_at": date.Now(ctx), "summary": blankToNil(summary)}); err != nil {
			return err
		}
		if assessment.LeadID != nil {
			lead, err := model.Find[leads.Lead](ctx, *assessment.LeadID)
			if err != nil && !db.IsNotFound(err) {
				return err
			}
			if err == nil && (lead.Stage == leads.NewLead || lead.Stage == leads.CheckupBooked) {
				note := fmt.Sprintf("%s done: %s.", assessment.Name, countFindings(findings))
				if err := leads.Move(ctx, &lead, leads.CheckupDone, note, by); err != nil {
					return err
				}
			}
		}
		if assessment.ClientID != nil {
			if err := record(ctx, *assessment, by, fmt.Sprintf("Finished the %s: %s.", assessment.Name, countFindings(findings))); err != nil {
				return err
			}
		}
		counts := map[Risk]int{}
		for _, finding := range findings {
			counts[finding.Risk]++
		}

		return catalog.Publish(ctx, "assessments.assessment_completed", assessment.ClientID, map[string]any{
			"assessment": brief(*assessment), "findings": findings, "counts": counts,
		})
	})
}

func countFindings(findings []Finding) string {
	counts := map[Risk]int{}
	for _, finding := range findings {
		counts[finding.Risk]++
	}
	if len(findings) == 0 {
		return "no findings"
	}
	parts := []string{}
	for _, risk := range risks {
		if counts[risk] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[risk], risk))
		}
	}
	noun := "findings"
	if len(findings) == 1 {
		noun = "finding"
	}

	return fmt.Sprintf("%d %s (%s)", len(findings), noun, strings.Join(parts, ", "))
}

func record(ctx context.Context, assessment Assessment, by *models.User, description string) error {
	entry := activity.Entry{
		ClientID: *assessment.ClientID, Module: "assessments", Description: description,
		URL: fmt.Sprintf("/checkups/%d", assessment.ID),
	}
	if by != nil {
		entry.UserID = &by.ID
	}
	_, err := activity.Record(ctx, entry)

	return err
}

func brief(assessment Assessment) map[string]any {
	return map[string]any{
		"id": assessment.ID, "name": assessment.Name, "lead_id": assessment.LeadID, "client_id": assessment.ClientID,
		"company": assessment.Company, "performed_on": assessment.PerformedOn, "status": assessment.Status,
		"summary": assessment.Summary,
	}
}

// attachClient files a converted lead's checkups under its new client.
func attachClient(ctx context.Context, e leads.LeadConverted) error {
	_, err := model.Query[Assessment]().WhereEq("lead_id", e.Lead.ID).WhereNull("client_id").
		Update(ctx, db.Values{"client_id": e.Client.ID})

	return err
}
