package automations

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"tradehall/core/models"
)

// Spec is what a new version holds.
type Spec struct {
	Trigger        string
	Code           string
	AllowedDomains []string
	Source         Source
	Prompt         *string
	Summary        *string
	DryRun         *db.JSON[DryRun]
	CreatedBy      *int64
}

// createAutomation saves an automation with its own staff account holding the role, and makes the
// spec its first live version. Call it inside a transaction.
func createAutomation(ctx context.Context, name string, description *string, roleID int64, spec Spec) (Automation, error) {
	password, err := hash.Make(ctx, str.Random(48))
	if err != nil {
		return Automation{}, err
	}
	account := models.User{
		Name:     name,
		Email:    "automation-" + strings.ToLower(str.Random(16)) + "@automations.tradehall.invalid",
		RoleID:   &roleID,
		Password: password,
	}
	if err := model.Create(ctx, &account); err != nil {
		return Automation{}, err
	}

	automation := Automation{Name: name, Description: description, UserID: account.ID, Trigger: spec.Trigger}
	if err := model.Create(ctx, &automation); err != nil {
		return automation, err
	}
	_, err = saveVersion(ctx, &automation, spec)

	return automation, err
}

// saveVersion adds a version and makes it live.
func saveVersion(ctx context.Context, automation *Automation, spec Spec) (Version, error) {
	latest, err := model.Query[Version]().WhereEq("automation_id", automation.ID).Max[*int](ctx, "number")
	if err != nil {
		return Version{}, err
	}

	number := 1
	if latest != nil {
		number = *latest + 1
	}

	domains := spec.AllowedDomains
	if domains == nil {
		domains = []string{}
	}
	version := Version{
		AutomationID:   automation.ID,
		Number:         number,
		Trigger:        spec.Trigger,
		Code:           spec.Code,
		AllowedDomains: db.NewJSON(domains),
		Source:         spec.Source,
		Prompt:         spec.Prompt,
		Summary:        spec.Summary,
		DryRun:         spec.DryRun,
		CreatedBy:      spec.CreatedBy,
	}
	if err := model.Create(ctx, &version); err != nil {
		return version, err
	}

	return version, makeLive(ctx, automation, version)
}

// makeLive runs version from now on. Rolling back is making an older version live.
func makeLive(ctx context.Context, automation *Automation, version Version) error {
	return model.Update(ctx, automation, db.Values{"version_id": version.ID, "trigger": version.Trigger})
}

// changes reports whether a spec differs from the live version.
func changes(live *Version, spec Spec) bool {
	if live == nil {
		return true
	}

	return live.Trigger != spec.Trigger || live.Code != spec.Code ||
		strings.Join(live.AllowedDomains.V, ",") != strings.Join(spec.AllowedDomains, ",")
}
