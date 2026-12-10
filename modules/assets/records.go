package assets

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/activity"
	"tradehall/core/catalog"
	"tradehall/core/models"
)

// ErrOtherClientsSite is returned when an asset names a site that belongs to another client.
var ErrOtherClientsSite = errors.New("that site belongs to another client")

// Details are what staff enter about an asset.
type Details struct {
	SiteID         *int64
	Name           string
	Kind           Kind
	Status         Status
	Manufacturer   *string
	Model          *string
	Serial         *string
	AssignedTo     *string
	PurchasedOn    *date.Date
	WarrantyEndsOn *date.Date
	IPAddress      *string
	Notes          *string
	PortalVisible  bool
}

func (d Details) values() db.Values {
	kind, status := d.Kind, d.Status
	if !slices.Contains(kinds, string(kind)) {
		kind = "other"
	}
	if !slices.Contains(statuses, string(status)) {
		status = InUse
	}

	return db.Values{
		"site_id": d.SiteID, "name": strings.TrimSpace(d.Name), "kind": string(kind), "status": string(status),
		"manufacturer": blankNil(d.Manufacturer), "model": blankNil(d.Model), "serial": blankNil(d.Serial),
		"assigned_to": blankNil(d.AssignedTo), "purchased_on": d.PurchasedOn, "warranty_ends_on": d.WarrantyEndsOn,
		"ip_address": blankNil(d.IPAddress), "notes": blankNil(d.Notes), "portal_visible": d.PortalVisible,
	}
}

func detailsOf(asset Asset) Details {
	return Details{
		SiteID: asset.SiteID, Name: asset.Name, Kind: asset.Kind, Status: asset.Status, Manufacturer: asset.Manufacturer,
		Model: asset.Model, Serial: asset.Serial, AssignedTo: asset.AssignedTo, PurchasedOn: asset.PurchasedOn,
		WarrantyEndsOn: asset.WarrantyEndsOn, IPAddress: asset.IPAddress, Notes: asset.Notes, PortalVisible: asset.PortalVisible,
	}
}

// checkSite makes sure a site, when given, belongs to the client.
func checkSite(ctx context.Context, clientID int64, siteID *int64) error {
	if siteID == nil {
		return nil
	}
	exists, err := model.Query[Site]().WhereEq("id", *siteID).WhereEq("client_id", clientID).Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return ErrOtherClientsSite
	}

	return nil
}

// Add records one of a client's assets.
func Add(ctx context.Context, clientID int64, details Details, by *models.User) (Asset, error) {
	if err := checkSite(ctx, clientID, details.SiteID); err != nil {
		return Asset{}, err
	}
	values := details.values()
	now := date.Now(ctx)
	values["client_id"], values["created_at"], values["updated_at"] = clientID, now, now
	id, err := db.Table("assets").InsertGetID(ctx, values)
	if err != nil {
		return Asset{}, err
	}
	asset, err := findAsset(ctx, id)
	if err != nil {
		return asset, err
	}
	if err := record(ctx, asset.ClientID, assetPath(asset), by, "Added the asset "+asset.Name+"."); err != nil {
		return asset, err
	}

	return asset, catalog.Publish(ctx, "assets.asset_added", &asset.ClientID, map[string]any{"asset": payload(asset)})
}

// Change saves new details. A new warranty end date starts its reminders over.
func Change(ctx context.Context, asset Asset, details Details) (Asset, error) {
	if err := checkSite(ctx, asset.ClientID, details.SiteID); err != nil {
		return asset, err
	}
	values := details.values()
	values["updated_at"] = date.Now(ctx)
	if dateString(details.WarrantyEndsOn) != dateString(asset.WarrantyEndsOn) {
		values["warranty_reminder"] = nil
	}
	if _, err := db.Table("assets").WhereEq("id", asset.ID).Update(ctx, values); err != nil {
		return asset, err
	}

	return findAsset(ctx, asset.ID)
}

// MoveTo gives an asset to another client. It leaves its site, which belongs to the old client.
func MoveTo(ctx context.Context, asset Asset, clientID int64) (Asset, error) {
	if _, err := db.Table("assets").WhereEq("id", asset.ID).Update(ctx, db.Values{
		"client_id": clientID, "site_id": nil, "updated_at": date.Now(ctx),
	}); err != nil {
		return asset, err
	}

	return findAsset(ctx, asset.ID)
}

// Remove deletes an asset.
func Remove(ctx context.Context, asset Asset) error {
	return model.Delete(ctx, &asset)
}

// SiteDetails are what staff enter about a site.
type SiteDetails struct {
	Name    string
	Address *string
	Notes   *string
}

func (d SiteDetails) values() db.Values {
	return db.Values{"name": strings.TrimSpace(d.Name), "address": blankNil(d.Address), "notes": blankNil(d.Notes)}
}

// AddSite records one of a client's locations.
func AddSite(ctx context.Context, clientID int64, details SiteDetails, by *models.User) (Site, error) {
	values := details.values()
	now := date.Now(ctx)
	values["client_id"], values["created_at"], values["updated_at"] = clientID, now, now
	id, err := db.Table("asset_sites").InsertGetID(ctx, values)
	if err != nil {
		return Site{}, err
	}
	site, err := findSite(ctx, id)
	if err != nil {
		return site, err
	}

	return site, record(ctx, clientID, clientPath(clientID), by, "Added the site "+site.Name+".")
}

// ChangeSite saves a site's new details.
func ChangeSite(ctx context.Context, site Site, details SiteDetails) (Site, error) {
	values := details.values()
	values["updated_at"] = date.Now(ctx)
	if _, err := db.Table("asset_sites").WhereEq("id", site.ID).Update(ctx, values); err != nil {
		return site, err
	}

	return findSite(ctx, site.ID)
}

// RemoveSite deletes a site. Its assets stay, without a site.
func RemoveSite(ctx context.Context, site Site) error {
	return model.Delete(ctx, &site)
}

func record(ctx context.Context, clientID int64, url string, by *models.User, description string) error {
	entry := activity.Entry{ClientID: clientID, Module: "assets", Description: description, URL: url}
	if by != nil {
		entry.UserID = &by.ID
	}
	_, err := activity.Record(ctx, entry)

	return err
}

func payload(a Asset) map[string]any {
	row := map[string]any{
		"id": a.ID, "client_id": a.ClientID, "site_id": a.SiteID, "name": a.Name, "kind": a.Kind, "status": a.Status,
		"manufacturer": a.Manufacturer, "model": a.Model, "serial": a.Serial, "assigned_to": a.AssignedTo,
		"purchased_on": a.PurchasedOn, "warranty_ends_on": a.WarrantyEndsOn, "portal_visible": a.PortalVisible, "path": assetPath(a),
		"site": nil,
	}
	if a.Site != nil {
		row["site"] = a.Site.Name
	}

	return row
}

func assetPath(a Asset) string {
	return fmt.Sprintf("/assets/%d", a.ID)
}

func clientPath(clientID int64) string {
	return fmt.Sprintf("/clients/%d/assets", clientID)
}

func dateString(d *date.Date) string {
	if d == nil {
		return ""
	}

	return d.String()
}

func blankNil(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}

	return &trimmed
}
