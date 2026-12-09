package assessments

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/modules/agreements"
	"tradehall/modules/invoicing"
	"tradehall/modules/leads"
	"tradehall/modules/proposals"
)

const writeProposals = "proposals.proposals.manage"

// suggestedQuantities reads the checkup's head counts, to price a per-user or per-device plan.
func suggestedQuantities(answers []Answer) map[agreements.Pricing]int {
	counts := map[agreements.Pricing]int{agreements.PerUser: 1, agreements.PerDevice: 1, agreements.Flat: 1}
	for _, answer := range answers {
		if answer.Value == nil {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(*answer.Value))
		if err != nil || n < 1 {
			continue
		}
		switch answer.ItemKey {
		case "people":
			counts[agreements.PerUser] = n
		case "computers":
			counts[agreements.PerDevice] = n
		}
	}

	return counts
}

func authorizeProposal(r *web.Request) error {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, manageAssessments); err != nil {
		return err
	}

	return access.Authorize(r, user, writeProposals)
}

// createProposal handles GET /checkups/{assessment}/proposal/create.
func createProposal(r *web.Request) *web.Response {
	if err := authorizeProposal(r); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, manageAssessments)
	if err != nil {
		return web.Fail(err)
	}
	if assessment.Status != Completed {
		return web.Redirect(assessmentPath(assessment))
	}
	answers, err := model.Query[Answer]().WhereEq("assessment_id", assessment.ID).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	plans, err := model.Query[agreements.Plan]().WhereEq("active", true).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Assessments/Proposal", inertia.Props{
		"assessment": summary(assessment, answers), "plans": plans, "quantities": suggestedQuantities(answers),
		"title": "IT support for " + assessment.Company, "expires_on": date.Today(r).AddDays(30),
		"proposal_id": assessment.ProposalID,
	})
}

type ProposalForm struct {
	Title     string     `json:"title"`
	Intro     *string    `json:"intro"`
	PlanID    *int64     `json:"plan_id"`
	Quantity  int        `json:"quantity"`
	ExpiresOn date.Date  `json:"expires_on"`
	Lines     []LineForm `json:"lines"`
}

func (f *ProposalForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.Intro, rule.Max(20_000)),
		rule.Field(&f.PlanID, model.Exists[agreements.Plan]()),
		rule.Field(&f.Quantity, rule.Min(1), rule.Max(10_000)),
		rule.Field(&f.ExpiresOn, rule.Required),
		rule.Field(&f.Lines, rule.Max(30)),
	)
}

type LineForm struct {
	Description string          `json:"description"`
	Quantity    numeric.Decimal `json:"quantity"`
	UnitPrice   numeric.Decimal `json:"unit_price"`
}

func (f *LineForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Description, rule.Required, rule.Max(255)),
		rule.Field(&f.Quantity, rule.Required, rule.DecimalBetween(0, 2), rule.Min(0)),
		rule.Field(&f.UnitPrice, rule.Required, rule.DecimalBetween(0, 2), rule.Min(0)),
	)
}

// storeProposal handles POST /checkups/{assessment}/proposal: a draft proposal from the findings,
// with the plan they're offered. A lead gets a client record so the proposal has somewhere to go.
func storeProposal(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := authorizeProposal(r); err != nil {
		return web.Fail(err)
	}
	assessment, err := staffAssessment(r, manageAssessments)
	if err != nil {
		return web.Fail(err)
	}
	if assessment.Status != Completed {
		return web.Back().WithError("title", "Finish the checkup before writing its proposal.")
	}
	input, err := r.Validate[ProposalForm]()
	if err != nil {
		return web.Fail(err)
	}
	if input.ExpiresOn.Before(date.Today(r)) {
		return web.Back().WithError("expires_on", "Pick a day from today on.")
	}
	var plan *agreements.Plan
	if input.PlanID != nil {
		found, err := model.Find[agreements.Plan](r, *input.PlanID)
		if err != nil {
			return web.Fail(err)
		}
		plan = &found
	}
	offer := Offer{Title: input.Title, Plan: plan, Quantity: max(input.Quantity, 1), ExpiresOn: input.ExpiresOn}
	if input.Intro != nil {
		offer.Intro = strings.TrimSpace(*input.Intro)
	}
	for _, line := range input.Lines {
		offer.Lines = append(offer.Lines, invoicing.Line{Description: strings.TrimSpace(line.Description), Quantity: line.Quantity, UnitPrice: line.UnitPrice})
	}
	proposal, err := WriteProposal(r, &assessment, offer, user)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Proposal drafted. Read it over, then send it.")

	return web.Redirect(fmt.Sprintf("/proposals/%d", proposal.ID))
}

// Offer is what a checkup's proposal sells: an ongoing plan and one-time work.
type Offer struct {
	Title     string
	Intro     string
	Plan      *agreements.Plan
	Quantity  int
	ExpiresOn date.Date
	// Lines are one-time charges, such as onboarding, billed when the client accepts.
	Lines []invoicing.Line
}

// WriteProposal drafts a proposal from a finished checkup. A lead gets a client record first, and
// the lead's checkups move to it.
func WriteProposal(ctx context.Context, assessment *Assessment, offer Offer, by *models.User) (proposals.Proposal, error) {
	var proposal proposals.Proposal
	clientID := assessment.ClientID
	if clientID == nil {
		if assessment.LeadID == nil {
			return proposal, ErrNoSubject
		}
		lead, err := model.Find[leads.Lead](ctx, *assessment.LeadID)
		if err != nil {
			return proposal, err
		}
		client, err := leads.LinkClient(ctx, &lead, by)
		if err != nil {
			return proposal, err
		}
		clientID = &client.ID
		if _, err := model.Query[Assessment]().WhereEq("lead_id", lead.ID).WhereNull("client_id").
			Update(ctx, db.Values{"client_id": client.ID}); err != nil {
			return proposal, err
		}
		assessment.ClientID = clientID
	}

	answers, err := model.Query[Answer]().WhereEq("assessment_id", assessment.ID).Get(ctx)
	if err != nil {
		return proposal, err
	}
	err = proposals.Save(ctx, &proposal, proposals.Content{
		ClientID: *clientID, Title: offer.Title, Body: ProposalBody(BuildReport(*assessment, answers), offer),
		ExpiresOn: offer.ExpiresOn, DueDays: 30, Lines: offer.Lines,
	})
	if err != nil {
		return proposal, err
	}
	values := db.Values{"proposal_id": proposal.ID, "plan_id": nil, "plan_quantity": nil}
	if offer.Plan != nil {
		values["plan_id"], values["plan_quantity"] = offer.Plan.ID, offer.Quantity
	}
	if err := model.Update(ctx, assessment, values); err != nil {
		return proposal, err
	}

	return proposal, record(ctx, *assessment, by, fmt.Sprintf("Drafted proposal %s from the %s.", proposal.Number, assessment.Name))
}

// ProposalBody writes the proposal in Markdown: what the checkup found, insurance readiness, the
// plan, and what happens next.
func ProposalBody(report Report, offer Offer) string {
	var b strings.Builder
	if offer.Intro != "" {
		b.WriteString(offer.Intro + "\n\n")
	}

	b.WriteString("## What we found\n\n")
	fmt.Fprintf(&b, "On %s we walked through %s's network, computers, accounts, email, and backups.", report.PerformedOn.Format("January 2"), report.Company)
	if len(report.Findings) == 0 {
		b.WriteString(" We didn't find anything that needs fixing right away.\n\n")
	} else {
		fmt.Fprintf(&b, " We found %s to fix.\n\n", plural(len(report.Findings), "thing", "things"))
	}
	if report.Summary != nil && *report.Summary != "" {
		b.WriteString(*report.Summary + "\n\n")
	}
	for _, risk := range risks {
		group := []ReportFinding{}
		for _, finding := range report.Findings {
			if finding.Risk == risk {
				group = append(group, finding)
			}
		}
		if len(group) == 0 {
			continue
		}
		fmt.Fprintf(&b, "### %s\n\n", riskHeading(risk))
		for _, finding := range group {
			fmt.Fprintf(&b, "- **%s**", strings.TrimSpace(finding.Finding))
			if finding.Recommendation != "" {
				fmt.Fprintf(&b, " %s", strings.TrimSpace(finding.Recommendation))
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	if report.InsuranceTotal > 0 {
		b.WriteString("## Cyber insurance readiness\n\n")
		fmt.Fprintf(&b, "Cyber insurance applications ask about these controls. %d of %d are in place today.", report.InsuranceReady, report.InsuranceTotal)
		gaps, unverified := []string{}, 0
		for _, item := range report.Insurance {
			switch item.Status {
			case Gap:
				gaps = append(gaps, item.Prompt)
			case Unverified:
				unverified++
			}
		}
		if len(gaps) > 0 {
			b.WriteString(" Missing today:\n\n")
			for _, gap := range gaps {
				fmt.Fprintf(&b, "- %s\n", gap)
			}
		}
		if unverified > 0 {
			fmt.Fprintf(&b, "\n%s still to confirm, which we'll check as part of getting started.\n", plural(unverified, "control is", "controls are"))
		}
		b.WriteString("\n")
	}

	if offer.Plan != nil {
		plan := offer.Plan
		fmt.Fprintf(&b, "## Ongoing support: %s\n\n", plan.Name)
		if plan.Description != nil && *plan.Description != "" {
			b.WriteString(strings.TrimSpace(*plan.Description) + "\n\n")
		}
		b.WriteString(planPrice(*plan, offer.Quantity))
		if plan.IncludedHours.Sign() > 0 {
			fmt.Fprintf(&b, ", with %s of support each month included", plural(trimNumber(plan.IncludedHours), "hour", "hours"))
		}
		b.WriteString(". It starts the day you accept and bills monthly. Support beyond the included time is billed by the hour.\n\n")
	}

	b.WriteString("## Next steps\n\n")
	if len(offer.Lines) > 0 {
		b.WriteString("The pricing below covers the one-time work to get started, invoiced when you accept. ")
	}
	b.WriteString("Accept this proposal and we'll schedule the work, starting with the highest risks.\n")

	return b.String()
}

func riskHeading(risk Risk) string {
	switch risk {
	case Critical:
		return "Fix now"
	case High:
		return "Fix soon"
	case Medium:
		return "Plan to fix"
	}

	return "Worth doing"
}

func planPrice(plan agreements.Plan, quantity int) string {
	price := money(plan.Price)
	switch plan.Pricing {
	case agreements.PerUser, agreements.PerDevice:
		unit := "user"
		if plan.Pricing == agreements.PerDevice {
			unit = "device"
		}
		total := plan.Price.Mul(numeric.FromInt(int64(quantity)))

		return fmt.Sprintf("%s a %s a month for %s: %s a month", price, unit, plural(quantity, unit, unit+"s"), money(total))
	}

	return price + " a month"
}

func money(amount numeric.Decimal) string {
	f, _ := strconv.ParseFloat(amount.Round(2).String(), 64)
	whole := strconv.FormatInt(int64(f), 10)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	cents := int64(f*100+0.5) % 100
	if cents == 0 {
		return "$" + whole
	}

	return fmt.Sprintf("$%s.%02d", whole, cents)
}

func trimNumber(n numeric.Decimal) any {
	text := n.Round(2).String()
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}
	if i, err := strconv.Atoi(text); err == nil {
		return i
	}

	return text
}

func plural(n any, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}

	return fmt.Sprintf("%v %s", n, many)
}

// startAgreement puts the client on the plan a checkup's proposal offered once they accept it.
func startAgreement(ctx context.Context, e proposals.ProposalAccepted) error {
	assessment, err := model.Query[Assessment]().WhereEq("proposal_id", e.Proposal.ID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	if assessment.PlanID == nil {
		return nil
	}
	plan, err := model.Find[agreements.Plan](ctx, *assessment.PlanID)
	if db.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	quantity := 1
	if assessment.PlanQuantity != nil {
		quantity = *assessment.PlanQuantity
	}
	notes := fmt.Sprintf("Started when proposal %s was accepted.", e.Proposal.Number)
	_, err = agreements.Start(ctx, e.Proposal.ClientID, agreements.Terms{
		PlanID: &plan.ID, Name: plan.Name, Pricing: plan.Pricing, Price: plan.Price, Quantity: quantity,
		IncludedHours: plan.IncludedHours, StartsOn: date.Today(ctx), Notes: &notes,
	}, nil)

	return err
}
