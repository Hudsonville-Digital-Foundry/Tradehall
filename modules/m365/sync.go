package m365

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"tradehall/core/models"
)

// User is a member of a client tenant as the last sync read it.
type User struct {
	ID       int64  `json:"id"`
	TenantID int64  `json:"tenant_id" db:"tenant_id"`
	ObjectID string `json:"object_id"`
	Name     string `json:"name"`
	// Principal is the user's sign-in name, such as ada@contoso.com.
	Principal string            `json:"user_principal_name" db:"user_principal_name"`
	Enabled   bool              `json:"enabled"`
	Licenses  db.JSON[[]string] `json:"licenses"`
	// MFARegistered is nil when the tenant couldn't report it, such as without Entra ID P1.
	MFARegistered *bool     `json:"mfa_registered" db:"mfa_registered"`
	Admin         *bool     `json:"admin"`
	CreatedAt     time.Time `json:"-"`
	UpdatedAt     time.Time `json:"-"`
}

func (User) TableName() string { return "m365_users" }

// Licensed says the user holds at least one license.
func (u User) Licensed() bool { return len(u.Licenses.V) > 0 }

type graphSKU struct {
	SKUID         string `json:"skuId"`
	PartNumber    string `json:"skuPartNumber"`
	AppliesTo     string `json:"appliesTo"`
	Status        string `json:"capabilityStatus"`
	ConsumedUnits int    `json:"consumedUnits"`
	PrepaidUnits  struct {
		Enabled int `json:"enabled"`
	} `json:"prepaidUnits"`
}

type graphUser struct {
	ID               string `json:"id"`
	DisplayName      string `json:"displayName"`
	UserPrincipal    string `json:"userPrincipalName"`
	AccountEnabled   bool   `json:"accountEnabled"`
	UserType         string `json:"userType"`
	AssignedLicenses []struct {
		SKUID string `json:"skuId"`
	} `json:"assignedLicenses"`
}

type registration struct {
	ID              string `json:"id"`
	IsMFARegistered bool   `json:"isMfaRegistered"`
	IsAdmin         bool   `json:"isAdmin"`
}

// freeSeats is the prepaid count above which a SKU is a free or viral offer, such as Power
// Automate Free, rather than something the client pays for.
const freeSeats = 10_000

// productNames are the names people know the common SKUs by.
var productNames = map[string]string{
	"O365_BUSINESS_ESSENTIALS": "Microsoft 365 Business Basic",
	"O365_BUSINESS_PREMIUM":    "Microsoft 365 Business Standard",
	"SPB":                      "Microsoft 365 Business Premium",
	"O365_BUSINESS":            "Microsoft 365 Apps for business",
	"OFFICESUBSCRIPTION":       "Microsoft 365 Apps for enterprise",
	"EXCHANGESTANDARD":         "Exchange Online (Plan 1)",
	"EXCHANGEENTERPRISE":       "Exchange Online (Plan 2)",
	"EXCHANGEARCHIVE_ADDON":    "Exchange Online Archiving",
	"STANDARDPACK":             "Office 365 E1",
	"ENTERPRISEPACK":           "Office 365 E3",
	"ENTERPRISEPREMIUM":        "Office 365 E5",
	"SPE_E3":                   "Microsoft 365 E3",
	"SPE_E5":                   "Microsoft 365 E5",
	"SPE_F1":                   "Microsoft 365 F3",
	"AAD_PREMIUM":              "Microsoft Entra ID P1",
	"AAD_PREMIUM_P2":           "Microsoft Entra ID P2",
	"EMS":                      "Enterprise Mobility + Security E3",
	"ATP_ENTERPRISE":           "Microsoft Defender for Office 365 (Plan 1)",
	"Microsoft_Teams_Premium":  "Teams Premium",
	"POWER_BI_PRO":             "Power BI Pro",
	"PROJECTPROFESSIONAL":      "Project Plan 3",
	"VISIOCLIENT":              "Visio Plan 2",
	"MCOEV":                    "Teams Phone Standard",
}

func productName(partNumber string) string {
	if name, ok := productNames[partNumber]; ok {
		return name
	}

	return partNumber
}

// Synced is what a sync found.
type Synced struct {
	Licenses            int  `json:"licenses"`
	Added               int  `json:"subscriptions_added"`
	Users               int  `json:"users"`
	Licensed            int  `json:"licensed_users"`
	WithoutMFA          int  `json:"licensed_users_without_mfa"`
	MFAKnown            bool `json:"mfa_known"`
	DisabledButLicensed int  `json:"disabled_users_with_licenses"`
}

// Sync reads a consented tenant's licenses, users, and MFA registration. Seats in use fill each
// subscription's assigned count, matched by SKU; a paid SKU with no subscription gets one, billing
// nothing. With the tenant's seats_follow_microsoft on, seats follow Microsoft's count too, and so
// does any agreement they bill. A failure is kept on the tenant and returned.
func Sync(ctx context.Context, tenant Tenant, by *models.User) (Synced, error) {
	synced, err := read(ctx, tenant, by)
	now := date.Now(ctx)
	values := db.Values{"graph_synced_at": now, "graph_error": nil, "updated_at": now}
	if err != nil {
		message := err.Error()
		values = db.Values{"graph_error": message, "updated_at": now}
	}
	if _, saveErr := db.Table("m365_tenants").WhereEq("id", tenant.ID).Update(ctx, values); saveErr != nil {
		return synced, saveErr
	}

	return synced, err
}

var errNotConnected = errors.New("connect the tenant first: an admin of it has to let the app read it")

func read(ctx context.Context, tenant Tenant, by *models.User) (Synced, error) {
	var synced Synced
	app, ok, err := savedApp(ctx)
	if err != nil {
		return synced, err
	}
	if !ok {
		return synced, ErrNoApp
	}
	directory := tenant.Domain
	if tenant.TenantID != nil {
		directory = *tenant.TenantID
	}
	consented := tenant.GraphConsentedAt != nil && tenant.TenantID != nil
	if !consented && directory == "" {
		return synced, errNotConnected
	}
	bearer, err := token(ctx, app, directory)
	if err != nil {
		if !consented {
			return synced, fmt.Errorf("%w (Microsoft said: %s)", errNotConnected, err.Error())
		}
		return synced, err
	}
	// An admin who approved through a link staff sent them lands on Tradehall signed out, so a
	// token that works is the sign their consent went through.
	if !consented {
		directoryID := tokenTenant(bearer)
		if directoryID == "" && tenant.TenantID == nil {
			return synced, errNotConnected
		}
		if tenant, err = Connected(ctx, tenant, directoryID); err != nil {
			return synced, err
		}
	}

	skus, err := list[graphSKU](ctx, bearer, "/subscribedSkus")
	if err != nil {
		return synced, fmt.Errorf("reading licenses: %w", err)
	}
	partNumbers := map[string]string{}
	for _, sku := range skus {
		partNumbers[sku.SKUID] = sku.PartNumber
		if sku.AppliesTo != "User" || sku.PrepaidUnits.Enabled >= freeSeats || (sku.PrepaidUnits.Enabled == 0 && sku.ConsumedUnits == 0) {
			continue
		}
		synced.Licenses++
		added, err := applySKU(ctx, tenant, sku, by)
		if err != nil {
			return synced, err
		}
		if added {
			synced.Added++
		}
	}

	users, err := list[graphUser](ctx, bearer, "/users?$select=id,displayName,userPrincipalName,accountEnabled,userType,assignedLicenses&$top=999")
	if err != nil {
		return synced, fmt.Errorf("reading users: %w", err)
	}
	registrations, err := list[registration](ctx, bearer, "/reports/authenticationMethods/userRegistrationDetails")
	var refused *GraphError
	switch {
	case errors.As(err, &refused) && refused.Forbidden():
		registrations, err = nil, nil
	case err != nil:
		return synced, fmt.Errorf("reading MFA registration: %w", err)
	}
	synced.MFAKnown = registrations != nil
	byID := map[string]registration{}
	for _, r := range registrations {
		byID[r.ID] = r
	}

	rows := []User{}
	now := date.Now(ctx)
	for _, u := range users {
		if u.UserType == "Guest" {
			continue
		}
		licenses := []string{}
		for _, l := range u.AssignedLicenses {
			if part, ok := partNumbers[l.SKUID]; ok {
				licenses = append(licenses, part)
			}
		}
		row := User{TenantID: tenant.ID, ObjectID: u.ID, Name: u.DisplayName, Principal: u.UserPrincipal, Enabled: u.AccountEnabled, Licenses: db.NewJSON(licenses), CreatedAt: now, UpdatedAt: now}
		if r, ok := byID[u.ID]; ok {
			mfa, admin := r.IsMFARegistered, r.IsAdmin
			row.MFARegistered, row.Admin = &mfa, &admin
		}
		rows = append(rows, row)
		synced.Users++
		if row.Licensed() {
			synced.Licensed++
			if row.Enabled && row.MFARegistered != nil && !*row.MFARegistered {
				synced.WithoutMFA++
			}
			if !row.Enabled {
				synced.DisabledButLicensed++
			}
		}
	}

	return synced, db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := model.Query[User]().WhereEq("tenant_id", tenant.ID).Delete(ctx); err != nil {
			return err
		}
		for chunk := range slices.Chunk(rows, 200) {
			if err := model.CreateMany(ctx, chunk); err != nil {
				return err
			}
		}

		return nil
	})
}

// applySKU fills the matching subscription from a SKU Microsoft reports, or adds one. It says
// whether it added one.
func applySKU(ctx context.Context, tenant Tenant, sku graphSKU, by *models.User) (bool, error) {
	var match *Subscription
	for i, subscription := range tenant.Subscriptions {
		if subscription.SKU != nil && strings.EqualFold(*subscription.SKU, sku.PartNumber) {
			match = &tenant.Subscriptions[i]
			break
		}
	}
	assigned := sku.ConsumedUnits
	if match == nil {
		part := sku.PartNumber
		_, err := SaveSubscription(ctx, tenant, nil, Plan{
			Product: productName(part), SKU: &part, Seats: sku.PrepaidUnits.Enabled, Assigned: &assigned,
			Term: Monthly, AutoRenew: true, BillsAs: NotBilled,
		}, by)

		return err == nil, err
	}
	plan := planOf(*match)
	plan.Assigned = &assigned
	if tenant.SeatsFollowMicrosoft {
		plan.Seats = sku.PrepaidUnits.Enabled
	}
	if _, err := db.Table("m365_subscriptions").WhereEq("id", match.ID).Update(ctx, db.Values{"microsoft_seats": sku.PrepaidUnits.Enabled}); err != nil {
		return false, err
	}
	if plan.Seats == match.Seats && match.Assigned != nil && *match.Assigned == assigned {
		return false, nil
	}
	_, err := SaveSubscription(ctx, tenant, match, plan, by)

	return false, err
}

// SyncAll syncs every consented tenant and returns how many it synced and how many failed.
func SyncAll(ctx context.Context) (int, int, error) {
	tenants, err := model.Query[Tenant]().With("subscriptions").WhereNotNull("graph_consented_at").OrderBy("id").Get(ctx)
	if err != nil {
		return 0, 0, err
	}
	failed := 0
	for _, tenant := range tenants {
		if _, err := Sync(ctx, tenant, nil); err != nil {
			failed++
		}
	}

	return len(tenants), failed, nil
}

type syncCommand struct{}

func (*syncCommand) Name() string { return "m365:sync" }
func (*syncCommand) Description() string {
	return "Read licenses, users, and MFA from every connected Microsoft 365 tenant"
}

func (*syncCommand) Run(ctx context.Context, out *console.Console) error {
	synced, failed, err := SyncAll(ctx)
	if err != nil {
		return err
	}
	out.Info(fmt.Sprintf("Synced %d tenants, %d failed.", synced, failed))

	return nil
}

func addGraphColumns(ctx context.Context) error {
	err := schema.Alter(ctx, "m365_tenants", func(table *schema.Blueprint) {
		table.Timestamp("graph_consented_at").Nullable()
		table.Timestamp("graph_synced_at").Nullable()
		table.Text("graph_error").Nullable()
		table.Boolean("seats_follow_microsoft").Default(false)
	})
	if err != nil {
		return err
	}
	if err := schema.Alter(ctx, "m365_subscriptions", func(table *schema.Blueprint) {
		table.Integer("microsoft_seats").Nullable()
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "m365_users", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tenant_id").References("m365_tenants").CascadeOnDelete()
		table.String("object_id").Length(64)
		table.String("name")
		table.String("user_principal_name")
		table.Boolean("enabled").Default(true)
		table.JSON("licenses").Default("[]")
		table.Boolean("mfa_registered").Nullable()
		table.Boolean("admin").Nullable()
		table.Timestamps()

		table.Index("tenant_id")
	})
}
