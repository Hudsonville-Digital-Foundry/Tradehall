package seeders

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/numeric"
	"go.laravel.com/str"

	"tradehall/actions"
	"tradehall/core/branding"
	"tradehall/core/fields"
	"tradehall/core/models"
	"tradehall/modules/agents"
	"tradehall/modules/chat"
	"tradehall/modules/contracts"
	"tradehall/modules/domains"
	"tradehall/modules/invoicing"
	"tradehall/modules/leads"
	"tradehall/modules/projects"
	"tradehall/modules/proposals"
	"tradehall/modules/support"
	"tradehall/modules/timesheets"
)

// demo seeds an owner, a technician, three clients with portal contacts, and some work in each
// module. Every person signs in with the password "password".
func demo(ctx context.Context) error {
	s := &seeding{ctx: ctx}

	ownerRole := s.role("Owner", "*")
	technicianRole := s.role("Technician",
		"clients.view",
		"support.tickets.view",
		"support.tickets.manage",
		"timesheets.time.log",
		"invoicing.invoices.view",
		"projects.projects.view",
		"projects.projects.manage",
		"proposals.proposals.view",
		"contracts.contracts.view",
		"forms.requests.view",
		"chat.use",
		"domains.domains.view",
		"leads.leads.view",
	)

	owner := s.user(models.User{Name: "Olivia Owner", Email: "owner@tradehall.test", RoleID: &ownerRole.ID})
	technician := s.user(models.User{Name: "Theo Technician", Email: "tech@tradehall.test", RoleID: &technicianRole.ID})

	agency := s.client(models.Client{Name: "Lakeshore Insurance Agency", Email: text("office@lakeshore.test"), Phone: text("616-555-0142")})
	bakery := s.client(models.Client{Name: "Main Street Bakery", Email: text("hello@mainstreetbakery.test")})
	cpa := s.client(models.Client{Name: "Riverbend CPA", Email: text("front@riverbend.test")})

	contact := s.user(models.User{Name: "Carla Contact", Email: "client@tradehall.test", ClientID: &agency.ID})
	partner := s.user(models.User{Name: "Rita Partner", Email: "rita@riverbend.test", ClientID: &cpa.ID})
	s.client(models.Client{Name: "Lakeshore Insurance, Holland office", Phone: text("616-555-0177"), ParentID: &agency.ID})
	s.contacts(&contact, &partner)
	s.contact(models.ClientContact{ClientID: agency.ID, Name: "Dan Whitfield", Title: text("Agency principal"),
		Email: text("dan@lakeshore.test"), Phone: text("616-555-0143"), IsPrimary: true, Notes: text("Signs off on anything over $500.")})
	s.contact(models.ClientContact{ClientID: agency.ID, Name: "Priya Shah", Title: text("Office manager"),
		Email: text("billing@lakeshore.test"), Phone: text("616-555-0144"), IsBilling: true})
	s.contact(models.ClientContact{ClientID: bakery.ID, Name: "Marco Lopez", Title: text("Owner"),
		Phone: text("616-555-0190"), IsPrimary: true, Notes: text("Text before 6 AM, calls after 2 PM.")})

	if s.err != nil {
		return s.err
	}

	today := date.Today(ctx)

	_, err := invoicing.Issue(ctx, invoicing.Draft{
		ClientID: agency.ID,
		IssuedOn: today.AddDays(-20),
		DueOn:    today.AddDays(10),
		Notes:    text("Monthly managed IT plan."),
		Lines: []invoicing.Line{
			{Description: "Managed IT, 8 workstations", Quantity: decimal("8"), UnitPrice: decimal("45.00")},
			{Description: "Network and Wi-Fi monitoring", Quantity: decimal("1"), UnitPrice: decimal("60.00")},
		},
	})
	if err != nil {
		return err
	}

	// A bakery invoice that has gone overdue with part of it paid in cash, and a CPA invoice paid by
	// two checks this month.
	overdue, err := invoicing.Issue(ctx, invoicing.Draft{
		ClientID: bakery.ID,
		IssuedOn: today.AddDays(-45),
		DueOn:    today.AddDays(-15),
		Lines:    []invoicing.Line{{Description: "Wi-Fi troubleshooting", Quantity: decimal("2"), UnitPrice: decimal("125.00")}},
	})
	if err != nil {
		return err
	}
	paid, err := invoicing.Issue(ctx, invoicing.Draft{
		ClientID: cpa.ID,
		IssuedOn: today.AddDays(-12),
		DueOn:    today.AddDays(18),
		Lines:    []invoicing.Line{{Description: "Tax season workstation tune-up", Quantity: decimal("4"), UnitPrice: decimal("95.00")}},
	})
	if err != nil {
		return err
	}
	if err := recordPayment(ctx, &overdue, &owner, invoicing.PaymentDraft{Amount: decimal("100.00"), Method: invoicing.Cash, PaidOn: today.AddDays(-10)}); err != nil {
		return err
	}
	first, second := "1047", "1052"
	deposit := "Dropped off at the office with a note about the second check"
	if err := recordPayment(ctx, &paid, &owner, invoicing.PaymentDraft{Amount: decimal("200.00"), Method: invoicing.Check, Reference: &first, Memo: &deposit, PaidOn: today.AddDays(-6)}); err != nil {
		return err
	}
	if err := recordPayment(ctx, &paid, &owner, invoicing.PaymentDraft{Amount: paid.Balance(), Method: invoicing.Check, Reference: &second, PaidOn: today.AddDays(-1)}); err != nil {
		return err
	}

	if _, err := timesheets.Log(ctx, &owner, agency.ID, today, decimal("1.50"), "Printer driver rollout"); err != nil {
		return err
	}
	if _, err := timesheets.Log(ctx, &technician, bakery.ID, today, decimal("3.00"), "Ran cable for the new access points"); err != nil {
		return err
	}

	_, err = support.OpenTicket(ctx, cpa.ID, &partner, "Nobody can get email this morning",
		"Outlook keeps asking everyone for a password and then failing. We have clients coming in at 10.", support.Urgent)
	if err != nil {
		return err
	}
	ticket, err := support.OpenTicket(ctx, agency.ID, &contact, "Front desk printer jams every morning",
		"The printer at reception jams on the first job each day. Can someone take a look?", support.High)
	if err != nil {
		return err
	}
	_, err = support.Reply(ctx, &ticket, &owner, "Thanks Carla. We'll stop by Thursday morning to check the rollers.", false)
	if err != nil {
		return err
	}
	_, err = support.OpenTicket(ctx, bakery.ID, &owner, "Set up the new point-of-sale tablet",
		"Opened on the bakery's behalf after their call.", support.Normal)
	if err != nil {
		return err
	}

	_, err = invoicing.StartPlan(ctx, invoicing.Plan{
		ClientID: agency.ID,
		Interval: invoicing.Monthly,
		StartsOn: date.Date{Year: today.Year, Month: today.Month, Day: 1}.AddMonths(1),
		DueDays:  15,
		Notes:    text("Monthly managed IT plan."),
		Lines:    []invoicing.PlanLine{{Description: "Managed IT, 8 workstations", Quantity: decimal("8"), UnitPrice: decimal("45.00")}},
	})
	if err != nil {
		return err
	}

	if err := seedProject(ctx, today, bakery, &owner, &technician); err != nil {
		return err
	}
	if err := seedCustomFields(ctx, today, []models.Client{agency, bakery, cpa}, owner, technician, ticket); err != nil {
		return err
	}
	if err := seedProposals(ctx, today, agency, cpa, &owner, &partner); err != nil {
		return err
	}

	if err := seedIntake(ctx, today, agency, contact, owner, technician); err != nil {
		return err
	}

	if err := seedChat(ctx, &owner, &technician); err != nil {
		return err
	}
	if err := seedDomains(ctx, today, agency, bakery, cpa); err != nil {
		return err
	}
	if err := seedLeads(ctx, today, &owner); err != nil {
		return err
	}

	agentRole := s.role("Support agent",
		"clients.view",
		"clients.manage",
		"support.tickets.view",
		"support.tickets.manage",
		"invoicing.invoices.view",
		"projects.projects.view",
		"proposals.proposals.view",
		"contracts.contracts.view",
	)
	if s.err != nil {
		return s.err
	}
	for _, key := range []string{"support", "intake"} {
		if err := agentFromPreset(ctx, key, agentRole); err != nil {
			return err
		}
	}

	return nil
}

// seedCustomFields adds the fields a consultancy might track on clients and tickets, and fills
// them in.
func seedCustomFields(ctx context.Context, today date.Date, clients []models.Client, owner, technician models.User, ticket support.Ticket) error {
	definitions := []fields.Field{
		{Entity: "client", Key: "lead_stage", Label: "Lead stage", Type: fields.Select, ShowInList: true,
			Options: db.NewJSON([]string{"New lead", "Contacted", "Proposal sent", "Active client", "Former client"})},
		{Entity: "client", Key: "referral_source", Label: "Referral source", Type: fields.Text, ShowInList: true},
		{Entity: "client", Key: "account_manager", Label: "Account manager", Type: fields.User, VisibleToClient: true},
		{Entity: "client", Key: "renewal_date", Label: "Plan renewal", Type: fields.Date, VisibleToClient: true},
		{Entity: "client", Key: "services", Label: "Services", Type: fields.MultiSelect, VisibleToClient: true,
			Options: db.NewJSON([]string{"Managed IT", "Networking", "Cameras", "Phones", "Backups"})},
		{Entity: "ticket", Key: "site", Label: "Site", Type: fields.Select, ShowInList: true, VisibleToClient: true,
			Options: db.NewJSON([]string{"Main office", "Branch office", "Remote"})},
	}
	for i := range definitions {
		definitions[i].Position = i + 1
		if definitions[i].Options.V == nil {
			definitions[i].Options = db.NewJSON([]string{})
		}
		if err := model.Create(ctx, &definitions[i]); err != nil {
			return err
		}
	}

	values := []fields.Values{
		{"lead_stage": "Active client", "referral_source": "Chamber of commerce", "account_manager": owner.ID,
			"renewal_date": today.AddMonths(4).String(), "services": []string{"Managed IT", "Networking", "Backups"}},
		{"lead_stage": "Proposal sent", "referral_source": "Riverbend CPA", "account_manager": technician.ID,
			"services": []string{"Networking", "Cameras"}},
		{"lead_stage": "Active client", "referral_source": "Website", "account_manager": owner.ID,
			"renewal_date": today.AddMonths(9).String(), "services": []string{"Managed IT", "Phones"}},
	}
	for i, client := range clients {
		if err := fields.SaveNew(ctx, "client", client.ID, values[i]); err != nil {
			return err
		}
	}

	return fields.SaveNew(ctx, "ticket", ticket.ID, fields.Values{"site": "Main office"})
}

func seedProject(ctx context.Context, today date.Date, client models.Client, owner, technician *models.User) error {
	due := today.AddDays(21)
	project := projects.Project{
		ClientID:    client.ID,
		Name:        "Point-of-sale and Wi-Fi refresh",
		Description: text("Replace the old register with a tablet POS and split guest Wi-Fi from the shop network."),
		DueOn:       &due,
	}
	if err := model.Create(ctx, &project); err != nil {
		return err
	}

	inDays := func(days int) *date.Date {
		day := today.AddDays(days)
		return &day
	}
	tasks := []projects.Task{
		{Title: "Site survey", Status: projects.Done, AssigneeID: &technician.ID, VisibleToClient: true},
		{Title: "Order access points", Status: projects.Done, AssigneeID: &owner.ID, VisibleToClient: true},
		{Title: "Install access points", Status: projects.Doing, AssigneeID: &technician.ID, DueOn: inDays(-1), VisibleToClient: true},
		{Title: "Configure guest network", Status: projects.Todo, AssigneeID: &technician.ID, DueOn: inDays(4), VisibleToClient: true},
		{Title: "Confirm margin on hardware quote", Status: projects.Todo, AssigneeID: &owner.ID, DueOn: inDays(1)},
		{Title: "Schedule the cutover with the bakery", Status: projects.Todo, AssigneeID: &owner.ID, DueOn: inDays(9), VisibleToClient: true},
	}
	for _, task := range tasks {
		task.ProjectID = project.ID
		if err := model.Create(ctx, &task); err != nil {
			return err
		}
	}

	survey := projects.Milestone{ProjectID: project.ID, Name: "Site survey and design", Amount: decimal("350.00")}
	if err := model.Create(ctx, &survey); err != nil {
		return err
	}
	if err := projects.CompleteMilestone(ctx, &survey, owner); err != nil {
		return err
	}

	return model.Create(ctx, &projects.Milestone{
		ProjectID: project.ID, Name: "Network installed", Amount: decimal("1200.00"), DueOn: inDays(14),
	})
}

const managedServicesTemplate = `This agreement is between {business} and {client}, starting {date}.

## Services

{business} looks after {client}'s computers, network, and accounts as its IT department:

- Monitoring, updates, and patching for every covered workstation
- Help by ticket, email, or phone during business hours
- A Tech Checkup each quarter

## Fees and payment

Monthly fees are invoiced on the first of the month and due in 15 days. Project work is quoted separately.

## Term

Month to month. Either side may end it with 30 days' written notice.

## Data

{client} owns its data. When the agreement ends, {business} hands over every password and admin account.`

// seedProposals adds a contract template, a contract the CPA signed, and a proposal waiting on the
// insurance agency.
func seedProposals(ctx context.Context, today date.Date, agency, cpa models.Client, owner, partner *models.User) error {
	brand, err := branding.Current(ctx)
	if err != nil {
		return err
	}
	template := contracts.Template{Name: "Managed services agreement", Body: managedServicesTemplate}
	if err := model.Create(ctx, &template); err != nil {
		return err
	}

	signed, err := contracts.CreateDraft(ctx, cpa.ID, "Managed services agreement",
		contracts.Fill(template.Body, cpa, brand.Name, today.AddDays(-30)))
	if err != nil {
		return err
	}
	if err := contracts.Send(ctx, &signed, owner, false); err != nil {
		return err
	}
	signature := contracts.Signature{User: partner, Name: partner.Name, IP: "203.0.113.24", UserAgent: "Mozilla/5.0 (Macintosh)"}
	if err := contracts.Sign(ctx, &signed, signature); err != nil {
		return err
	}

	agreement, err := contracts.CreateDraft(ctx, agency.ID, "Managed services agreement",
		contracts.Fill(template.Body, agency, brand.Name, today))
	if err != nil {
		return err
	}

	var proposal proposals.Proposal
	err = proposals.Save(ctx, &proposal, proposals.Content{
		ClientID: agency.ID,
		Title:    "Office network refresh and managed IT",
		Body: `## Where you are

Your office runs on a consumer router and two Wi-Fi extenders, and the front desk loses its connection most afternoons. Backups run to a USB drive nobody checks.

## What we'll do

1. Replace the router and extenders with a business gateway, a switch, and three ceiling access points.
2. Split guest Wi-Fi from the office network.
3. Set up nightly cloud backups for the shared drive, tested every month.
4. Take over day-to-day IT under the managed services agreement below.

## Timeline

Two visits over one week, after hours, so nobody loses a working day.`,
		ExpiresOn:  today.AddDays(21),
		DueDays:    15,
		ContractID: &agreement.ID,
		Lines: []invoicing.Line{
			{Description: "Gateway, switch, and three access points", Quantity: decimal("1"), UnitPrice: decimal("1850.00")},
			{Description: "Installation and configuration (hours)", Quantity: decimal("8"), UnitPrice: decimal("95.00")},
			{Description: "Backup setup and first restore test", Quantity: decimal("1"), UnitPrice: decimal("250.00")},
		},
	})
	if err != nil {
		return err
	}

	return proposals.Send(ctx, &proposal, owner)
}

// agentFromPreset adds an agent that stays idle until ANTHROPIC_API_KEY is set.
func seedChat(ctx context.Context, owner, technician *models.User) error {
	thread, err := chat.Start(ctx, owner, chat.NewThread{
		Title: "Lakeshore printer",
		Staff: []models.User{*technician},
		Body: "@Theo Technician can you swing by Lakeshore on Thursday for the printer? Carla says it jams on the " +
			"first job every morning.",
	})
	if err != nil {
		return err
	}
	if _, err := chat.Post(ctx, thread, technician, "Yes. I'll bring a roller kit. My guess is humidity, since that "+
		"back room has no HVAC."); err != nil {
		return err
	}
	_, err = chat.Post(ctx, thread, owner, "Thanks. Log your time on the ticket when you're done.")

	return err
}

func agentFromPreset(ctx context.Context, key string, role models.Role) error {
	var preset agents.Preset
	for _, candidate := range agents.Presets() {
		if candidate.Key == key {
			preset = candidate
		}
	}

	password, err := hash.Make(ctx, str.Random(48))
	if err != nil {
		return err
	}
	account := models.User{Name: preset.Name, Email: key + "-agent@agents.tradehall.invalid", Password: password, RoleID: &role.ID}
	if err := model.Create(ctx, &account); err != nil {
		return err
	}

	agent := agents.Agent{
		Name:         preset.Name,
		Description:  text(preset.Description),
		UserID:       account.ID,
		Model:        agents.DefaultModel,
		Effort:       "medium",
		Instructions: preset.Instructions,
		Tools:        db.NewJSON(preset.Tools),
		Signals:      db.NewJSON(preset.Signals),
		Active:       true,
	}
	if preset.Intake {
		agent.IntakeKey = text("demo-" + key)
	}

	return model.Create(ctx, &agent)
}

// seeding keeps the first error so the record-making steps read as a list.
type seeding struct {
	ctx      context.Context
	err      error
	password string
}

func (s *seeding) role(name string, permissions ...string) models.Role {
	role := models.Role{Name: name}
	if s.err != nil {
		return role
	}
	if s.err = model.Create(s.ctx, &role); s.err != nil {
		return role
	}
	for _, permission := range permissions {
		if s.err = model.Create(s.ctx, &models.RolePermission{RoleID: role.ID, Permission: permission}); s.err != nil {
			return role
		}
	}

	return role
}

func (s *seeding) user(user models.User) models.User {
	if s.err != nil {
		return user
	}
	if s.password == "" {
		if s.password, s.err = hash.Make(s.ctx, "password"); s.err != nil {
			return user
		}
	}

	verified := time.Now()
	user.Password = s.password
	user.EmailVerifiedAt = &verified
	s.err = model.Create(s.ctx, &user)

	return user
}

func (s *seeding) client(client models.Client) models.Client {
	if s.err == nil {
		s.err = model.Create(s.ctx, &client)
	}

	return client
}

func text(value string) *string {
	return &value
}

func decimal(value string) numeric.Decimal {
	return numeric.MustParse(value)
}

func recordPayment(ctx context.Context, invoice *invoicing.Invoice, by *models.User, draft invoicing.PaymentDraft) error {
	draft.RecordedByID = &by.ID
	_, err := invoicing.RecordPayment(ctx, invoice, draft)

	return err
}

// seedDomains adds domains as a Cloudflare sync would find them, without a connection, so the demo
// never calls Cloudflare.
func seedDomains(ctx context.Context, today date.Date, agency, bakery, cpa models.Client) error {
	cloudflareNS := []string{"ada.ns.cloudflare.com", "bob.ns.cloudflare.com"}
	records := func(name string, extra ...domains.Record) []domains.Record {
		return append([]domains.Record{
			{Type: "A", Name: name, Content: "203.0.113.24", Proxied: true, TTL: 1},
			{Type: "CNAME", Name: "www." + name, Content: name, Proxied: true, TTL: 1},
			{Type: "MX", Name: name, Content: "aspmx.l.google.com", TTL: 3600},
			{Type: "TXT", Name: name, Content: "v=spf1 include:_spf.google.com ~all", TTL: 3600},
		}, extra...)
	}
	day := func(days int) *date.Date {
		d := today.AddDays(days)
		return &d
	}
	yes, no := true, false
	account, active, strict, full, on, redaction := "Main account", "active", "strict", "full", "active", "redaction"
	plan := "Free Website"
	now := time.Now()
	all := []domains.Domain{
		{
			Name: "lakeshoreinsurance.com", ClientID: &agency.ID, Registrar: domains.Cloudflare, Status: &active,
			RegisteredOn: day(-1400), ExpiresOn: day(24), AutoRenew: &no, Locked: &yes, PrivacyMode: &redaction,
			ZoneID: text("023e105f4ecef8ad9ca31a8372d0c353"), ZoneStatus: &active, Plan: &plan, SSLMode: &strict, DNSSEC: &on, Registrant: text("Lakeshore Insurance Agency LLC"),
			PortalVisible: true, PortalFields: db.NewJSON([]string{domains.ShowRegistration, domains.ShowSecurity, domains.ShowNameservers, domains.ShowDNS}),
			NameServers: db.NewJSON(cloudflareNS), DNSRecords: db.NewJSON(records("lakeshoreinsurance.com",
				domains.Record{Type: "CNAME", Name: "portal.lakeshoreinsurance.com", Content: "agency.ezlynx.test", TTL: 1})),
		},
		{
			Name: "lakeshore.insure", ClientID: &agency.ID, Registrar: domains.Cloudflare, Status: &active,
			RegisteredOn: day(-300), ExpiresOn: day(65), AutoRenew: &yes, Locked: &yes, PrivacyMode: &redaction,
			ZoneID: text("023e105f4ecef8ad9ca31a8372d0c353"), ZoneStatus: &active, Plan: &plan, SSLMode: &full, DNSSEC: text("disabled"),
			PortalVisible: true, PortalFields: db.NewJSON([]string{domains.ShowRegistration, domains.ShowNameservers}),
			NameServers: db.NewJSON(cloudflareNS), DNSRecords: db.NewJSON(records("lakeshore.insure")),
		},
		{
			Name: "mainstreetbakery.com", ClientID: &bakery.ID, Registrar: domains.Cloudflare, Status: &active,
			RegisteredOn: day(-2100), ExpiresOn: day(9), AutoRenew: &yes, Locked: &yes, PrivacyMode: &redaction,
			ZoneID: text("023e105f4ecef8ad9ca31a8372d0c353"), ZoneStatus: &active, Plan: &plan, SSLMode: &strict, DNSSEC: &on,
			PortalVisible: true, PortalFields: db.NewJSON([]string{domains.ShowRegistration, domains.ShowNameservers}),
			NameServers: db.NewJSON(cloudflareNS), DNSRecords: db.NewJSON(records("mainstreetbakery.com")),
		},
		{
			Name: "riverbendcpa.com", ClientID: &cpa.ID, Registrar: domains.Elsewhere, ExpiresOn: day(140),
			OriginalRegistrar: text("GoDaddy.com, LLC"), ZoneID: text("9a7806061c88ada191ed06f989cc3dac"), ZoneStatus: &active, Plan: &plan, SSLMode: &full, DNSSEC: text("disabled"),
			Notes:         text("Registered at GoDaddy under the partners' account. Transfer to Cloudflare at renewal."),
			PortalVisible: true, PortalFields: db.NewJSON([]string{domains.ShowRegistration, domains.ShowNameservers}),
			NameServers: db.NewJSON(cloudflareNS), DNSRecords: db.NewJSON(records("riverbendcpa.com")),
		},
		{
			Name: "tradehall-demo.dev", Registrar: domains.Cloudflare, Status: &active,
			RegisteredOn: day(-40), ExpiresOn: day(325), AutoRenew: &yes, Locked: &yes, PrivacyMode: &redaction,
			PortalFields: db.NewJSON([]string{domains.ShowRegistration, domains.ShowNameservers}),
			NameServers:  db.NewJSON([]string{}), DNSRecords: db.NewJSON([]domains.Record{}),
		},
	}
	for _, domain := range all {
		domain.AccountName = &account
		domain.SyncedAt = &now
		if err := model.Create(ctx, &domain); err != nil {
			return err
		}
	}

	err := domains.SaveOptions(ctx, domains.Options{
		ReminderDays: []int{60, 30, 14, 7, 1}, PortalFields: []string{domains.ShowRegistration, domains.ShowNameservers},
		BillRenewals: true, RenewalPrice: numeric.FromInt(25), RenewalMarkup: numeric.FromInt(50),
	})
	if err != nil {
		return err
	}
	// lakeshore.insure renewed last month, which billed the agency.
	renewed, err := model.Query[domains.Domain]().WhereEq("name", "lakeshore.insure").First(ctx)
	if err != nil {
		return err
	}
	cost := numeric.MustParse("70.00")
	if err := model.Update(ctx, &renewed, db.Values{"renewal_cost": cost}); err != nil {
		return err
	}
	_, err = domains.Renewed(ctx, renewed, day(-300))

	return err
}

// seedLeads adds two referral partners and leads at each open stage, one due a follow-up today.
func seedLeads(ctx context.Context, today date.Date, owner *models.User) error {
	insurance, err := leads.AddPartner(ctx, leads.PartnerForm{Name: "Pat Kowalski", Company: text("Kowalski Insurance"), Kind: "insurance", Email: text("pat@kowalski.test")})
	if err != nil {
		return err
	}
	accountant, err := leads.AddPartner(ctx, leads.PartnerForm{Name: "Sam Ortiz", Company: text("Ortiz CPA"), Kind: "accounting"})
	if err != nil {
		return err
	}

	due := today
	later := today.AddDays(5)
	prospects := []struct {
		details leads.Details
		stage   leads.Stage
		note    string
	}{
		{leads.Details{Company: "Harbor Dental", ContactName: text("Dr. Maya Chen"), PartnerID: &insurance.ID, FollowUpOn: &due,
			Notes: text("Cyber insurance renewal asks for MFA and tested backups. Front desk shares one login.")}, leads.NewLead, ""},
		{leads.Details{Company: "Grand River Title", ContactName: text("Owen Brooks"), PartnerID: &accountant.ID, FollowUpOn: &later,
			Notes: text("Wi-Fi drops in the back office; wants someone local.")}, leads.CheckupBooked, "Booked a Tech Checkup for Friday morning."},
		{leads.Details{Company: "Sunset Physical Therapy", ContactName: text("Lena Park"), Source: leads.Website},
			leads.ProposalSent, "Sent the findings and a managed plan proposal."},
	}
	for _, prospect := range prospects {
		lead, err := leads.Create(ctx, prospect.details, owner)
		if err != nil {
			return err
		}
		if prospect.stage == leads.ProposalSent {
			if err := leads.Move(ctx, &lead, leads.CheckupDone, "", owner); err != nil {
				return err
			}
		}
		if prospect.stage != leads.NewLead {
			if err := leads.Move(ctx, &lead, prospect.stage, prospect.note, owner); err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *seeding) contact(contact models.ClientContact) {
	if s.err == nil {
		s.err = model.Create(s.ctx, &contact)
	}
}

// contacts adds the client contact each portal account would get from Settings > Users.
func (s *seeding) contacts(accounts ...*models.User) {
	for _, account := range accounts {
		if s.err == nil {
			s.err = actions.SyncContact(s.ctx, account)
		}
	}
}
