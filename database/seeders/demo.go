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

	"tradehall/core/models"
	"tradehall/modules/agents"
	"tradehall/modules/invoicing"
	"tradehall/modules/projects"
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
	)

	owner := s.user(models.User{Name: "Olivia Owner", Email: "owner@tradehall.test", RoleID: &ownerRole.ID})
	technician := s.user(models.User{Name: "Theo Technician", Email: "tech@tradehall.test", RoleID: &technicianRole.ID})

	agency := s.client(models.Client{Name: "Lakeshore Insurance Agency", Email: text("office@lakeshore.test"), Phone: text("616-555-0142")})
	bakery := s.client(models.Client{Name: "Main Street Bakery", Email: text("hello@mainstreetbakery.test")})
	cpa := s.client(models.Client{Name: "Riverbend CPA", Email: text("front@riverbend.test")})

	contact := s.user(models.User{Name: "Carla Contact", Email: "client@tradehall.test", ClientID: &agency.ID})
	partner := s.user(models.User{Name: "Rita Partner", Email: "rita@riverbend.test", ClientID: &cpa.ID})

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

	// A bakery invoice that has gone overdue, and a CPA invoice paid this month.
	_, err = invoicing.Issue(ctx, invoicing.Draft{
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
	if err := invoicing.MarkPaid(ctx, &paid); err != nil {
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

	agentRole := s.role("Support agent",
		"clients.view",
		"clients.manage",
		"support.tickets.view",
		"support.tickets.manage",
		"invoicing.invoices.view",
		"projects.projects.view",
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

// agentFromPreset adds an agent that stays idle until ANTHROPIC_API_KEY is set.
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
