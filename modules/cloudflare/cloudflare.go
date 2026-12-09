// Package cloudflare connects Tradehall to Cloudflare with read-only API tokens. It keeps the
// tokens, checks what each may read, and gives other modules a client: Domains reads registrations,
// zones, and DNS through it, and Websites reads traffic and Web Analytics. Tokens are managed in
// Settings > Cloudflare, which the Cloudflare card on Settings > Integrations links to.
package cloudflare

import (
	"context"
	"errors"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/integrations"
	"tradehall/core/models"
)

// ManagePermission lets a person connect, change, and remove Cloudflare tokens.
const ManagePermission = "cloudflare.connections.manage"

type Cloudflare struct {
	core.Defaults
}

func New() *Cloudflare {
	return &Cloudflare{}
}

func (*Cloudflare) Register(app *laravel.Registrar) error {
	app.Migrations(
		db.Migration{Name: "2026_12_09_510000_move_cloudflare_connections", Run: moveConnections},
		db.Migration{Name: "2026_12_09_520000_create_cloudflare_traffic_tables", Run: createTrafficTables},
	)
	app.Jobs(ReadTraffic{})
	app.Listeners(laravel.Listen(readConnectedTraffic))
	app.Commands(&checkCommand{}, &trafficCommand{})
	app.Schedule(func(_ context.Context, s *schedule.Schedule) {
		s.Command("cloudflare:check").DailyAt("05:40").WithoutOverlapping()
		s.Command("cloudflare:traffic").DailyAt("04:10").WithoutOverlapping()
	})
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
			route.Get("/settings/cloudflare", index)
			route.Post("/settings/cloudflare/connections", store)
			route.Put("/settings/cloudflare/connections/{connection}", update)
			route.Delete("/settings/cloudflare/connections/{connection}", destroy)
			route.Post("/settings/cloudflare/checks", storeCheck)
		})
	})

	return nil
}

func (*Cloudflare) Manifest() core.Manifest {
	return core.Manifest{
		ID:          "cloudflare",
		Name:        "Cloudflare",
		Version:     "0.1.0",
		Description: "Read-only Cloudflare API tokens that Domains and Websites read through.",
	}
}

func (*Cloudflare) Permissions() []core.Permission {
	return []core.Permission{{Key: ManagePermission, Label: "Connect and remove Cloudflare API tokens"}}
}

func (*Cloudflare) Settings() []core.SettingsSection {
	return []core.SettingsSection{{
		Label:       "Cloudflare",
		Href:        "/settings/cloudflare",
		Description: "The Cloudflare API tokens Domains and Websites read through, and what each may read.",
		Group:       core.Connections,
		Parent:      "/settings/integrations",
		Permission:  ManagePermission,
		Keywords:    []string{"api token", "dns", "analytics", "traffic"},
	}}
}

func (*Cloudflare) EncryptedColumns() []core.EncryptedColumn {
	return []core.EncryptedColumn{{Table: "cloudflare_connections", Column: "token"}}
}

func (*Cloudflare) Integrations() []integrations.Integration {
	return []integrations.Integration{{
		Key:         "cloudflare",
		Name:        "Cloudflare",
		Summary:     "Read domains, DNS, website traffic, and Web Analytics from one or more Cloudflare accounts.",
		Icon:        "globe",
		Permission:  ManagePermission,
		ManageHref:  "/settings/cloudflare",
		ManageLabel: "Manage Cloudflare tokens",
		Guide: []string{
			"Create a token under My Profile › API Tokens in Cloudflare with the read-only permissions Settings > Cloudflare lists.",
			"Add it on Settings > Cloudflare. Add one token per Cloudflare login, such as one for your account and one for a client's own.",
		},
		DocsURL: "https://hudsonville-digital-foundry.github.io/tradehall/docs/cloudflare/",
		Status:  status,
		Test:    testAll,
	}}
}

func status(ctx context.Context) (integrations.Status, error) {
	connections, err := model.Query[Connection]().OrderBy("name").Get(ctx)
	if err != nil || len(connections) == 0 {
		return integrations.Status{}, err
	}
	accounts := 0
	facts := []integrations.Fact{}
	for _, connection := range connections {
		accounts += len(connection.Accounts.V)
		facts = append(facts, integrations.Fact{Label: connection.Name, Value: describe(connection)})
	}

	return integrations.Status{
		Connected: true,
		Account:   fmt.Sprintf("%s, %s", plural(len(connections), "token"), plural(accounts, "account")),
		Facts:     facts,
	}, nil
}

// describe says which accounts a connection reaches and what its token can't read.
func describe(connection Connection) string {
	names := make([]string, len(connection.Accounts.V))
	for i, account := range connection.Accounts.V {
		names[i] = account.Name
	}
	text := strings.Join(names, ", ")
	if missing := Missing(connection); len(missing) > 0 {
		text += ". Can't read " + strings.Join(missing, ", ")
	}
	if connection.LastError != nil {
		text += ". Last error: " + *connection.LastError
	}

	return text
}

// Missing names what a connection's token can't read, from its last check.
func Missing(connection Connection) []string {
	if connection.CheckedAt == nil {
		return nil
	}
	missing := []string{}
	for _, permission := range Permissions {
		if permission.Ability != "" && !connection.Can(permission.Ability) {
			missing = append(missing, permission.Name)
		}
	}

	return missing
}

func testAll(ctx context.Context, _ string) (string, error) {
	checked, err := CheckAll(ctx)
	if err != nil {
		return "", err
	}
	if checked == 0 {
		return "", errors.New("no Cloudflare token is connected")
	}

	return fmt.Sprintf("Checked %s.", plural(checked, "token")), nil
}

// CheckAll checks every connection and returns how many it checked.
func CheckAll(ctx context.Context) (int, error) {
	connections, err := model.Query[Connection]().OrderBy("id").Get(ctx)
	if err != nil {
		return 0, err
	}
	for _, connection := range connections {
		if _, err := Check(ctx, connection); err != nil {
			return 0, err
		}
	}

	return len(connections), nil
}

type checkCommand struct{}

func (*checkCommand) Name() string { return "cloudflare:check" }
func (*checkCommand) Description() string {
	return "Check what each Cloudflare token can read"
}

func (*checkCommand) Run(ctx context.Context, out *console.Console) error {
	checked, err := CheckAll(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Checked %s.", plural(checked, "Cloudflare token")))

	return nil
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", n, noun)
}

func index(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	connections, err := model.Query[Connection]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	list := make([]map[string]any, len(connections))
	for i, connection := range connections {
		list[i] = map[string]any{"connection": connection, "missing": Missing(connection)}
	}

	return inertia.Render("Cloudflare/Settings", inertia.Props{"connections": list, "permissions": Permissions})
}

type ConnectionForm struct {
	Name      string `json:"name"`
	Token     string `json:"token"`
	AccountID string `json:"account_id"`
}

func (f *ConnectionForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(100)),
		rule.Field(&f.Token, rule.Max(200)),
		rule.Field(&f.AccountID, rule.Max(64)),
	)
}

// invalid points a Connect or Change failure at the field to fix.
func invalid(err error) *web.Response {
	var unreachable *Unreachable
	switch {
	case errors.As(err, &unreachable) && unreachable.OnAccount:
		return web.Invalid("account_id", unreachable.Message)
	case errors.As(err, &unreachable):
		return web.Invalid("token", unreachable.Message)
	default:
		return web.Invalid("token", "Couldn't reach Cloudflare: "+err.Error())
	}
}

func store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, ManagePermission); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ConnectionForm]()
	if err != nil {
		return web.Fail(err)
	}
	connection, err := Connect(r, form.Name, form.Token, form.AccountID, &user.ID)
	if err != nil {
		return invalid(err)
	}
	message := "Connected " + connection.Name + "."
	if missing := Missing(connection); len(missing) > 0 {
		message += " It can't read " + strings.Join(missing, ", ") + "."
	}
	inertia.Flash(r, "toast", message)

	return web.Redirect("/settings/cloudflare")
}

func update(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	connection, err := model.FromRoute[Connection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ConnectionForm]()
	if err != nil {
		return web.Fail(err)
	}
	if strings.TrimSpace(form.Name) == "" {
		return web.Invalid("name", "Give the token a name.")
	}
	if _, err := Change(r, connection, form.Name, form.Token, form.AccountID); err != nil {
		var unreachable *Unreachable
		if errors.As(err, &unreachable) || IsRefused(err) {
			return invalid(err)
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Saved.")

	return web.Redirect("/settings/cloudflare")
}

func destroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	connection, err := model.FromRoute[Connection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	if err := Remove(r, connection); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", connection.Name+" disconnected. Domains and website figures read through it stay.")

	return web.Redirect("/settings/cloudflare")
}

// storeCheck handles POST /settings/cloudflare/checks: check every token again now.
func storeCheck(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), ManagePermission); err != nil {
		return web.Fail(err)
	}
	checked, err := CheckAll(r)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf("Checked %s.", plural(checked, "token")))

	return web.Redirect("/settings/cloudflare")
}

type trafficCommand struct{}

func (*trafficCommand) Name() string { return "cloudflare:traffic" }
func (*trafficCommand) Description() string {
	return "Queue a read of every website's last two days of Cloudflare traffic"
}

func (*trafficCommand) Run(ctx context.Context, out *console.Console) error {
	// Two days, because Cloudflare can still be adding to the day before yesterday.
	queued, err := QueueTraffic(ctx, 2)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Queued %s.", plural(queued, "website")))

	return nil
}

// readConnectedTraffic reads a week of traffic for every website once a token is connected, so
// the panels fill in without waiting a night.
func readConnectedTraffic(ctx context.Context, _ ConnectionAdded) error {
	_, err := QueueTraffic(ctx, 7)

	return err
}
