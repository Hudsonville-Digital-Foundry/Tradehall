package assets

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/models"
)

// MaxImportRows is the most rows one import takes.
const MaxImportRows = 2000

// columns maps the headings a spreadsheet or another tool's export might use to an asset field.
var columns = map[string]string{
	"name": "name", "asset": "name", "asset name": "name", "device": "name", "device name": "name", "hostname": "name", "computer name": "name",
	"kind": "kind", "type": "kind", "category": "kind", "device type": "kind",
	"status": "status",
	"site":   "site", "location": "site", "office": "site",
	"manufacturer": "manufacturer", "make": "manufacturer", "brand": "manufacturer", "vendor": "manufacturer",
	"model":  "model",
	"serial": "serial", "serial number": "serial", "serial no": "serial", "service tag": "serial", "s/n": "serial",
	"assigned to": "assigned_to", "user": "assigned_to", "assigned": "assigned_to", "owner": "assigned_to",
	"purchased": "purchased_on", "purchased on": "purchased_on", "purchase date": "purchased_on",
	"warranty": "warranty_ends_on", "warranty ends": "warranty_ends_on", "warranty end": "warranty_ends_on",
	"warranty ends on": "warranty_ends_on", "warranty expires": "warranty_ends_on", "warranty expiration": "warranty_ends_on",
	"ip": "ip_address", "ip address": "ip_address",
	"notes": "notes", "note": "notes", "comments": "notes",
}

// kindWords maps common names for equipment to a Kind.
var kindWords = map[string]string{
	"desktop": "workstation", "pc": "workstation", "computer": "workstation", "workstation": "workstation", "imac": "workstation", "mac mini": "workstation",
	"laptop": "laptop", "notebook": "laptop", "macbook": "laptop",
	"server": "server", "nas": "server", "virtual machine": "server", "vm": "server",
	"network": "network", "switch": "network", "router": "network", "firewall": "network", "gateway": "network",
	"access point": "network", "ap": "network", "wifi": "network", "modem": "network",
	"printer": "printer", "copier": "printer", "scanner": "printer", "mfp": "printer",
	"phone": "phone", "desk phone": "phone", "mobile": "phone", "cell phone": "phone", "iphone": "phone",
	"tablet": "tablet", "ipad": "tablet",
	"camera": "camera", "nvr": "camera", "doorbell": "camera",
}

var statusWords = map[string]Status{
	"in use": InUse, "in_use": InUse, "active": InUse, "deployed": InUse,
	"spare": Spare, "in stock": Spare, "stock": Spare, "storage": Spare,
	"retired": Retired, "disposed": Retired, "decommissioned": Retired, "recycled": Retired,
}

// RowError says what's wrong with one row of an import, counted from 1 for the heading row.
type RowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

// Imported is what an import did. When Errors has anything, nothing was saved.
type Imported struct {
	Added      int        `json:"added"`
	Updated    int        `json:"updated"`
	SitesAdded int        `json:"sites_added"`
	Errors     []RowError `json:"errors"`
}

type importRow struct {
	line    int
	details Details
	site    string
	filled  map[string]bool
}

// Import reads a CSV of assets for a client. The first row names the columns; only name is
// required. A row whose serial matches one of the client's assets updates it, filling only the
// columns the row has; others are added. Sites are matched by name and added when new. When any
// row is wrong, nothing is saved and every problem is returned.
func Import(ctx context.Context, clientID int64, text string, by *models.User) (Imported, error) {
	result := Imported{Errors: []RowError{}}
	rows, problems := parseCSV(text)
	if len(problems) > 0 {
		result.Errors = problems
		return result, nil
	}

	existing, err := model.Query[Asset]().WhereEq("client_id", clientID).WhereNotNull("serial").Get(ctx)
	if err != nil {
		return result, err
	}
	bySerial := map[string]Asset{}
	for _, asset := range existing {
		bySerial[strings.ToLower(*asset.Serial)] = asset
	}
	sites, err := model.Query[Site]().WhereEq("client_id", clientID).Get(ctx)
	if err != nil {
		return result, err
	}
	siteIDs := map[string]int64{}
	for _, site := range sites {
		siteIDs[strings.ToLower(site.Name)] = site.ID
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		for _, row := range rows {
			if row.site != "" {
				key := strings.ToLower(row.site)
				id, ok := siteIDs[key]
				if !ok {
					if id, err = db.Table("asset_sites").InsertGetID(ctx, db.Values{
						"client_id": clientID, "name": row.site, "created_at": now, "updated_at": now,
					}); err != nil {
						return err
					}
					siteIDs[key] = id
					result.SitesAdded++
				}
				row.details.SiteID = &id
			}
			if row.details.Serial != nil {
				if asset, ok := bySerial[strings.ToLower(*row.details.Serial)]; ok {
					values := merge(detailsOf(asset), row).values()
					values["updated_at"] = now
					if dateString(asset.WarrantyEndsOn) != dateString(values["warranty_ends_on"].(*date.Date)) {
						values["warranty_reminder"] = nil
					}
					if _, err := db.Table("assets").WhereEq("id", asset.ID).Update(ctx, values); err != nil {
						return err
					}
					result.Updated++
					continue
				}
			}
			values := row.details.values()
			values["client_id"], values["created_at"], values["updated_at"] = clientID, now, now
			id, err := db.Table("assets").InsertGetID(ctx, values)
			if err != nil {
				return err
			}
			if row.details.Serial != nil {
				bySerial[strings.ToLower(*row.details.Serial)] = Asset{ID: id, ClientID: clientID, Serial: row.details.Serial}
			}
			result.Added++
		}

		return nil
	})
	if err != nil {
		return result, err
	}

	description := fmt.Sprintf("Imported assets: %d added, %d updated.", result.Added, result.Updated)
	return result, record(ctx, clientID, clientPath(clientID), by, description)
}

// merge lays the columns a row filled over an asset's details.
func merge(details Details, row importRow) Details {
	in := row.details
	if row.filled["name"] {
		details.Name = in.Name
	}
	if row.filled["kind"] {
		details.Kind = in.Kind
	}
	if row.filled["status"] {
		details.Status = in.Status
	}
	if row.filled["site"] {
		details.SiteID = in.SiteID
	}
	for field, pair := range map[string][2]**string{
		"manufacturer": {&details.Manufacturer, &in.Manufacturer}, "model": {&details.Model, &in.Model},
		"assigned_to": {&details.AssignedTo, &in.AssignedTo}, "ip_address": {&details.IPAddress, &in.IPAddress},
		"notes": {&details.Notes, &in.Notes},
	} {
		if row.filled[field] {
			*pair[0] = *pair[1]
		}
	}
	if row.filled["purchased_on"] {
		details.PurchasedOn = in.PurchasedOn
	}
	if row.filled["warranty_ends_on"] {
		details.WarrantyEndsOn = in.WarrantyEndsOn
	}

	return details
}

func parseCSV(text string) ([]importRow, []RowError) {
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	header, err := reader.Read()
	if err != nil {
		return nil, []RowError{{Row: 1, Message: "The file has no heading row. The first row names the columns, such as Name, Type, Serial."}}
	}
	fields := make([]string, len(header))
	hasName := false
	for i, heading := range header {
		key := strings.ToLower(strings.TrimSpace(heading))
		fields[i] = columns[key]
		hasName = hasName || fields[i] == "name"
	}
	if !hasName {
		return nil, []RowError{{Row: 1, Message: "No column is called Name, so the assets have no names."}}
	}

	rows, problems := []importRow{}, []RowError{}
	for line := 2; ; line++ {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			problems = append(problems, RowError{Row: line, Message: "Couldn't read this row: " + err.Error()})
			break
		}
		if blankRecord(record) {
			continue
		}
		if len(rows) == MaxImportRows {
			problems = append(problems, RowError{Row: line, Message: fmt.Sprintf("Import at most %d rows at a time.", MaxImportRows)})
			break
		}
		row, message := readRow(fields, record)
		if message != "" {
			problems = append(problems, RowError{Row: line, Message: message})
			continue
		}
		row.line = line
		rows = append(rows, row)
	}

	return rows, problems
}

func blankRecord(record []string) bool {
	for _, cell := range record {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}

	return true
}

func readRow(fields []string, record []string) (importRow, string) {
	row := importRow{details: Details{Kind: "other", Status: InUse, PortalVisible: true}, filled: map[string]bool{}}
	for i, cell := range record {
		if i >= len(fields) || fields[i] == "" {
			continue
		}
		value := strings.TrimSpace(cell)
		if value == "" {
			continue
		}
		field := fields[i]
		if len(value) > 255 && field != "notes" {
			return row, fmt.Sprintf("%s is longer than 255 characters.", field)
		}
		row.filled[field] = true
		text := value
		switch field {
		case "name":
			row.details.Name = value
		case "kind":
			row.details.Kind = kindOf(value)
		case "status":
			status, ok := statusWords[strings.ToLower(value)]
			if !ok {
				return row, fmt.Sprintf("Status %q isn't one of in use, spare, or retired.", value)
			}
			row.details.Status = status
		case "site":
			row.site = value
		case "manufacturer":
			row.details.Manufacturer = &text
		case "model":
			row.details.Model = &text
		case "serial":
			row.details.Serial = &text
		case "assigned_to":
			row.details.AssignedTo = &text
		case "ip_address":
			row.details.IPAddress = &text
		case "notes":
			row.details.Notes = &text
		case "purchased_on", "warranty_ends_on":
			day, ok := parseDay(value)
			if !ok {
				return row, fmt.Sprintf("%q isn't a date. Use 2027-03-31 or 3/31/2027.", value)
			}
			if field == "purchased_on" {
				row.details.PurchasedOn = &day
			} else {
				row.details.WarrantyEndsOn = &day
			}
		}
	}
	if row.details.Name == "" {
		return row, "The name is empty."
	}

	return row, ""
}

func kindOf(value string) Kind {
	lower := strings.ToLower(strings.TrimSpace(value))
	if kind, ok := kindWords[lower]; ok {
		return Kind(kind)
	}
	found, longest := "other", 0
	for word, kind := range kindWords {
		if len(word) > 3 && len(word) > longest && strings.Contains(lower, word) {
			found, longest = kind, len(word)
		}
	}

	return Kind(found)
}

var dayLayouts = []string{"2006-01-02", "1/2/2006", "01/02/2006", "1/2/06", "2006/01/02", "Jan 2, 2006", "January 2, 2006", "2-Jan-2006"}

func parseDay(value string) (date.Date, bool) {
	if day, err := date.Parse(value); err == nil {
		return day, true
	}
	for _, layout := range dayLayouts {
		if t, err := time.Parse(layout, value); err == nil {
			return date.Of(t), true
		}
	}

	return date.Date{}, false
}
