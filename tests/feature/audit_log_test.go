package feature_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/audit"
	"tradehall/core/models"
	"tradehall/core/tools"
	"tradehall/modules/contracts"
	"tradehall/modules/invoicing"
	"tradehall/tests"
)

func auditEntries(t *testing.T, c *laraveltest.Client, action string) []audit.Entry {
	t.Helper()

	entries, err := model.Query[audit.Entry]().WhereEq("action", action).OrderBy("id").Get(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	return entries
}

func onlyAuditEntry(t *testing.T, c *laraveltest.Client, action string) audit.Entry {
	t.Helper()

	entries := auditEntries(t, c, action)
	if len(entries) != 1 {
		t.Fatalf("the log has %d %s entries, want 1: %+v", len(entries), action, entries)
	}

	return entries[0]
}

func auditCall(c *laraveltest.Client, user *models.User, name string, input map[string]any) (any, error) {
	encoded, _ := json.Marshal(input)

	return core.RegistryFrom(c.Context()).Call(audit.Via(c.Context(), audit.ViaMCP), user, name, tools.Invocation{Arguments: jsontext.Value(encoded)})
}

func TestRoleAndPeopleChangesAreAudited(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	tech := tests.StaffWith(c, "clients.view")
	other := tests.StaffWith(c, "clients.view")
	role := "/settings/roles/" + itoa(*tech.RoleID)

	c.ActingAs(owner).Put(role, url.Values{"name": {"Tech"}, "permissions[]": {"clients.view", "support.tickets.view"}}).
		AssertRedirect("/settings/roles")
	entry := onlyAuditEntry(t, c, "role.updated")
	if entry.UserID == nil || *entry.UserID != owner.ID || entry.Via != audit.ViaWeb || entry.Actor != owner.Name ||
		!strings.Contains(entry.Summary, "granted support.tickets.view") || !strings.Contains(entry.Summary, "renamed it from") {
		t.Errorf("the role change reads %+v", entry)
	}

	c.ActingAs(owner).Put(role, url.Values{"name": {"Tech"}, "permissions[]": {"clients.view", "support.tickets.view"}}).
		AssertRedirect("/settings/roles")
	c.AssertDatabaseCount("audit_log", 1)

	c.ActingAs(owner).Put("/settings/users/"+itoa(tech.ID), url.Values{
		"name": {tech.Name}, "email": {tech.Email}, "role_id": {itoa(*other.RoleID)},
	}).AssertRedirect("/settings/users")
	changed := onlyAuditEntry(t, c, "user.role_changed")
	if changed.SubjectID == nil || *changed.SubjectID != tech.ID || !strings.Contains(changed.Summary, "role from Tech to") {
		t.Errorf("the role move reads %+v", changed)
	}

	c.ActingAs(owner).From("/settings/users").Post("/settings/users/"+itoa(tech.ID)+"/deactivation", nil).AssertRedirect("/settings/users")
	onlyAuditEntry(t, c, "user.deactivated")
	c.AssertDatabaseMissing("audit_log", db.Values{"action": "settings.changed"})
}

func TestSettingsPagesWithoutTheirOwnEntryAreLoggedByName(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)

	c.ActingAs(owner).WithIP("203.0.113.9").From("/settings/email").PutJSON("/settings/email/tracking", map[string]bool{"opens": true, "clicks": false}).
		AssertRedirect("/settings/email")
	entry := onlyAuditEntry(t, c, "settings.changed")
	if entry.Summary != "Changed Settings > Email" || entry.IP == nil || *entry.IP != "203.0.113.9" {
		t.Errorf("the settings change reads %+v", entry)
	}

	c.ActingAs(owner).Post("/settings/roles", url.Values{"permissions[]": {"clients.view"}}).AssertInvalid("name")
	c.ActingAs(owner).PutJSON("/settings/shortcuts", map[string]any{"shortcuts": map[string]string{}})
	contact := tests.ContactOf(c, tests.Client(c))
	c.ActingAs(contact).Put("/settings/profile", url.Values{"name": {"New name"}, "email": {contact.Email}})

	if entries, _ := model.Query[audit.Entry]().Get(c.Context()); len(entries) != 1 {
		t.Errorf("the log holds %+v", entries)
	}
}

func TestPortalViewsAreAudited(t *testing.T) {
	c := tests.New(t)
	staff := tests.StaffWith(c, access.Impersonate, "clients.view")
	client := tests.Client(c)
	contact := tests.ContactOf(c, client)
	signIn(c, staff)

	viewAs(c, contact)
	c.Delete("/impersonation").AssertRedirect("/clients/" + itoa(client.ID))

	for _, action := range []string{"impersonation.started", "impersonation.ended"} {
		entry := onlyAuditEntry(t, c, action)
		if entry.UserID == nil || *entry.UserID != staff.ID || entry.ClientID == nil || *entry.ClientID != client.ID {
			t.Errorf("%s reads %+v", action, entry)
		}
	}
	if started := onlyAuditEntry(t, c, "impersonation.started"); started.Details == nil ||
		started.Details.V["reason"] != "Checking the invoice they asked about" || started.Details.V["password"] != nil {
		t.Errorf("the start's details are %+v", started.Details)
	}
}

func TestToolCallsAreAuditedOnceAndWithoutSecrets(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)

	if _, err := auditCall(c, owner, "clients_update", map[string]any{"client_id": client.ID, "name": "Renamed Co"}); err != nil {
		t.Fatal(err)
	}
	entry := onlyAuditEntry(t, c, "tool.called")
	if entry.Via != audit.ViaMCP || entry.Tool == nil || *entry.Tool != "clients_update" || entry.ClientID == nil ||
		*entry.ClientID != client.ID || entry.Details.V["arguments"].(map[string]any)["name"] != "Renamed Co" {
		t.Errorf("the tool call reads %+v", entry)
	}

	if _, err := auditCall(c, owner, "clients_search", map[string]any{"query": "Renamed"}); err != nil {
		t.Fatal(err)
	}
	c.AssertDatabaseCount("audit_log", 1)

	invoice := issue(t, c, client)
	if _, err := auditCall(c, owner, "invoicing_void_invoice", map[string]any{"invoice_id": invoice.ID, "reason": "Wrong client"}); err != nil {
		t.Fatal(err)
	}
	voided := onlyAuditEntry(t, c, "invoice.voided")
	if voided.Tool == nil || *voided.Tool != "invoicing_void_invoice" || voided.Via != audit.ViaMCP || *voided.UserID != owner.ID {
		t.Errorf("the void reads %+v", voided)
	}
	if len(auditEntries(t, c, "tool.called")) != 1 {
		t.Error("a tool whose change logged itself shouldn't add a second entry")
	}

	viewer := tests.StaffWith(c, "clients.view")
	if _, err := auditCall(c, viewer, "invoicing_void_invoice", map[string]any{"invoice_id": invoice.ID}); tools.KindOf(err) != tools.KindDenied {
		t.Fatalf("a viewer voiding got %v", err)
	}
	if denied := onlyAuditEntry(t, c, "tool.denied"); *denied.UserID != viewer.ID {
		t.Errorf("the refusal reads %+v", denied)
	}

	clean := audit.Redact(map[string]any{
		"name": "ok", "password": "hunter2", "api_key": "sk-1", "auth_token": "t", "intake_key": "k",
		"nested": map[string]any{"client_secret": "s", "code": "123456"}, "long": strings.Repeat("x", 900),
	})
	for _, secret := range []string{"hunter2", "sk-1", "\"t\"", "\"s\"", "123456", "\"k\""} {
		if encoded, _ := json.Marshal(clean); strings.Contains(string(encoded), secret) {
			t.Errorf("%s survived redaction: %s", secret, encoded)
		}
	}
	if clean["name"] != "ok" || len(clean["long"].(string)) > 510 {
		t.Errorf("redaction changed what it shouldn't: %v", clean)
	}
}

func TestInvoicesContractsAndArchivingAreAudited(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	client := tests.Client(c)

	invoice := issue(t, c, client)
	issued := onlyAuditEntry(t, c, "invoice.issued")
	if issued.Via != audit.ViaSystem || issued.Actor != audit.SystemActor || issued.UserID != nil ||
		!strings.Contains(issued.Summary, invoice.Number) || !strings.Contains(issued.Summary, client.Name) {
		t.Errorf("an invoice issued with nobody signed in reads %+v", issued)
	}

	contract := sentContract(t, c, client)
	sent := onlyAuditEntry(t, c, "contract.sent")
	if sent.UserID == nil || sent.SubjectID == nil || *sent.SubjectID != contract.ID || !strings.Contains(sent.Summary, "Managed IT agreement") {
		t.Errorf("the sent contract reads %+v", sent)
	}
	if err := contracts.Withdraw(c.Context(), &contract); err != nil {
		t.Fatal(err)
	}
	onlyAuditEntry(t, c, "contract.withdrawn")

	c.ActingAs(owner).Post("/clients/"+itoa(client.ID)+"/archive", nil)
	archived := onlyAuditEntry(t, c, "client.archived")
	if *archived.UserID != owner.ID || *archived.ClientID != client.ID {
		t.Errorf("the archive reads %+v", archived)
	}

	reopened := issue(t, c, client)
	if err := invoicing.VoidInvoice(c.Context(), &reopened, ""); err != nil {
		t.Fatal(err)
	}
	onlyAuditEntry(t, c, "invoice.voided")
}

func TestOwnersReadTheAuditLogAndOverMCP(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	viewer := tests.StaffWith(c, "clients.view")
	tech := tests.StaffWith(c, "clients.view")
	c.ActingAs(owner).Put("/settings/roles/"+itoa(*tech.RoleID), url.Values{"name": {"Tech"}, "permissions[]": {"clients.view", "clients.manage"}})
	issue(t, c, tests.Client(c))

	c.ActingAs(viewer).Get("/settings/audit-log").AssertForbidden()
	res := c.ActingAs(owner).Get("/settings/audit-log").AssertOK().AssertInertia("Settings/AuditLog")
	if entries := res.Prop[[]map[string]any]("entries"); len(entries) != 2 || entries[0]["action"] != "invoice.issued" {
		t.Errorf("the log shows %v", entries)
	}
	res = c.ActingAs(owner).Get("/settings/audit-log?kind=role&person=" + itoa(owner.ID))
	if entries := res.Prop[[]map[string]any]("entries"); len(entries) != 1 || entries[0]["action"] != "role.updated" {
		t.Errorf("filtered to role changes, the log shows %v", entries)
	}
	c.ActingAs(owner).Get("/settings/audit-log?via=agent").AssertProp("entries", []any{})

	result, err := auditCall(c, owner, "audit_list", map[string]any{"kind": "invoice"})
	if err != nil {
		t.Fatal(err)
	}
	if entries := result.(map[string]any)["entries"].([]audit.Entry); len(entries) != 1 || entries[0].Action != "invoice.issued" {
		t.Errorf("audit_list gave %+v", entries)
	}
	if _, err := auditCall(c, viewer, "audit_list", nil); tools.KindOf(err) != tools.KindDenied {
		t.Errorf("a viewer reading the log got %v", err)
	}
}

func TestOwnersChooseHowLongTheLogKeepsEntries(t *testing.T) {
	c := tests.New(t)
	owner := tests.Owner(c)
	ctx := c.Context()

	old := audit.Entry{Actor: "Someone", Via: audit.ViaWeb, Action: "settings.changed", Summary: "Long ago"}
	if err := model.Create(ctx, &old); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &old, db.Values{"created_at": date.Now(ctx).Add(-200 * 24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}

	c.ActingAs(owner).From("/settings/audit-log").PutJSON("/settings/audit-log", map[string]int{"keep_days": 7}).AssertInvalid("keep_days")
	c.ActingAs(owner).From("/settings/audit-log").PutJSON("/settings/audit-log", map[string]int{"keep_days": 0}).AssertRedirect("/settings/audit-log")
	if deleted, err := audit.Prune(ctx); err != nil || deleted != 0 {
		t.Errorf("keeping forever pruned %d, %v", deleted, err)
	}

	c.ActingAs(owner).From("/settings/audit-log").PutJSON("/settings/audit-log", map[string]int{"keep_days": 90}).AssertRedirect("/settings/audit-log")
	if days, _ := audit.KeepDays(ctx); days != 90 {
		t.Errorf("the log keeps %d days", days)
	}
	if changes := auditEntries(t, c, "audit.retention_changed"); len(changes) != 2 || changes[1].Summary != "Changed how long the audit log keeps entries from forever to 90 days" {
		t.Errorf("the retention changes read %+v", changes)
	}

	c.Command("audit:prune").AssertSuccessful()
	c.AssertDatabaseMissing("audit_log", db.Values{"id": old.ID})
	c.AssertDatabaseCount("audit_log", 2)
}
