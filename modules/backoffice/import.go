package backoffice

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/models"
)

// MaxImportRows is the most rows one import takes.
const MaxImportRows = 1000

// columns maps the headings a budget spreadsheet might use to a cost field.
var columns = map[string]string{
	"name": "name", "item": "name", "cost": "name", "description": "name", "service": "name", "line item": "name",
	"account": "account", "vendor": "account", "provider": "account", "supplier": "account",
	"category": "category", "group": "category",
	"amount": "amount", "price": "amount", "cost per period": "amount", "$": "amount", "amount ($)": "amount",
	"cadence": "cadence", "billing": "cadence", "frequency": "cadence", "billed": "cadence", "period": "cadence", "interval": "cadence",
	"status": "status",
	"kind":   "kind", "type": "kind", "overhead or pass-through": "kind", "pass-through": "kind",
	"client": "client", "bill to": "client", "for client": "client",
	"starts": "starts_on", "start": "starts_on", "starts on": "starts_on", "start date": "starts_on", "start month": "starts_on",
	"next charge": "next_charge_on", "next charge on": "next_charge_on", "renews": "next_charge_on", "renews on": "next_charge_on",
	"renewal": "next_charge_on", "renewal date": "next_charge_on", "due": "next_charge_on", "charge date": "next_charge_on",
	"notes": "notes", "note": "notes", "comments": "notes",
}

var cadenceAliases = map[string]Cadence{
	"monthly": Monthly, "month": Monthly, "mo": Monthly, "/mo": Monthly, "per month": Monthly,
	"yearly": Yearly, "year": Yearly, "annual": Yearly, "annually": Yearly, "yr": Yearly, "/yr": Yearly, "per year": Yearly,
	"one-time": OneTime, "one time": OneTime, "one_time": OneTime, "once": OneTime, "one-off": OneTime,
}

var kindAliases = map[string]Kind{
	"overhead": Overhead, "ours": Overhead, "internal": Overhead,
	"pass-through": PassThrough, "pass through": PassThrough, "pass_through": PassThrough, "passthrough": PassThrough,
	"client": PassThrough, "bill to client": PassThrough, "billed to client": PassThrough,
}

// RowError says what's wrong with one row of an import, counted from 1 for the heading row.
type RowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

// Imported is what an import did. When Errors has anything, nothing was saved.
type Imported struct {
	Added         int        `json:"added"`
	Updated       int        `json:"updated"`
	AccountsAdded int        `json:"accounts_added"`
	Errors        []RowError `json:"errors"`
}

type importRow struct {
	line    int
	details CostDetails
	account string
	client  string
	filled  map[string]bool
}

// Import reads a CSV of costs. The first row names the columns; Name and Amount are required. A
// row whose account and name match a cost already kept updates it, filling only the columns the
// row has; others are added. Accounts are matched by name and added when new, and clients are
// matched by name. When any row is wrong, nothing is saved and every problem is returned.
func Import(ctx context.Context, text string) (Imported, error) {
	result := Imported{Errors: []RowError{}}
	rows, problems := parseCSV(text)

	clients, err := model.Query[models.Client]().Get(ctx)
	if err != nil {
		return result, err
	}
	clientIDs := map[string]int64{}
	for _, client := range clients {
		clientIDs[strings.ToLower(client.Name)] = client.ID
	}
	for i := range rows {
		if rows[i].client == "" {
			continue
		}
		id, ok := clientIDs[strings.ToLower(rows[i].client)]
		if !ok {
			problems = append(problems, RowError{Row: rows[i].line, Message: fmt.Sprintf("No client is called %q.", rows[i].client)})
			continue
		}
		rows[i].details.ClientID = &id
	}
	if len(problems) > 0 {
		slices.SortFunc(problems, func(a, b RowError) int { return a.Row - b.Row })
		result.Errors = problems
		return result, nil
	}

	accounts, err := model.Query[Account]().Get(ctx)
	if err != nil {
		return result, err
	}
	accountIDs := map[string]int64{}
	for _, account := range accounts {
		accountIDs[strings.ToLower(account.Name)] = account.ID
	}
	existing, err := model.Query[Cost]().Get(ctx)
	if err != nil {
		return result, err
	}
	byKey := map[string]Cost{}
	for _, cost := range existing {
		byKey[costKey(cost.AccountID, cost.Name)] = cost
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		for _, row := range rows {
			if row.account != "" {
				key := strings.ToLower(row.account)
				id, ok := accountIDs[key]
				if !ok {
					if id, err = db.Table("backoffice_accounts").InsertGetID(ctx, db.Values{
						"name": row.account, "created_at": now, "updated_at": now,
					}); err != nil {
						return err
					}
					accountIDs[key] = id
					result.AccountsAdded++
				}
				row.details.AccountID = &id
			}
			if cost, ok := byKey[costKey(row.details.AccountID, row.details.Name)]; ok {
				details := merge(costDetailsOf(cost), row)
				values := details.values()
				values["updated_at"] = now
				if dateString(cost.NextChargeOn) != dateString(details.NextChargeOn) {
					values["reminder"] = nil
				}
				if _, err := db.Table("backoffice_costs").WhereEq("id", cost.ID).Update(ctx, values); err != nil {
					return err
				}
				result.Updated++
				continue
			}
			values := row.details.values()
			values["created_at"], values["updated_at"] = now, now
			id, err := db.Table("backoffice_costs").InsertGetID(ctx, values)
			if err != nil {
				return err
			}
			byKey[costKey(row.details.AccountID, row.details.Name)] = Cost{ID: id, AccountID: row.details.AccountID, Name: row.details.Name}
			result.Added++
		}

		return nil
	})

	return result, err
}

func costKey(accountID *int64, name string) string {
	id := int64(0)
	if accountID != nil {
		id = *accountID
	}

	return fmt.Sprintf("%d:%s", id, strings.ToLower(strings.TrimSpace(name)))
}

// merge lays the columns a row filled over a cost's details.
func merge(details CostDetails, row importRow) CostDetails {
	in := row.details
	set := map[string]func(){
		"category": func() { details.Category = in.Category }, "amount": func() { details.Amount = in.Amount },
		"cadence": func() { details.Cadence = in.Cadence }, "status": func() { details.Status = in.Status },
		"kind": func() { details.Kind = in.Kind }, "client": func() { details.ClientID = in.ClientID },
		"starts_on": func() { details.StartsOn = in.StartsOn }, "next_charge_on": func() { details.NextChargeOn = in.NextChargeOn },
		"notes": func() { details.Notes = in.Notes },
	}
	for field, apply := range set {
		if row.filled[field] {
			apply()
		}
	}

	return details
}

func parseCSV(text string) ([]importRow, []RowError) {
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	header, err := reader.Read()
	if err != nil {
		return nil, []RowError{{Row: 1, Message: "The file has no heading row. The first row names the columns, such as Name, Account, Amount."}}
	}
	fields := make([]string, len(header))
	hasName, hasAmount := false, false
	for i, heading := range header {
		fields[i] = columns[strings.ToLower(strings.TrimSpace(heading))]
		hasName = hasName || fields[i] == "name"
		hasAmount = hasAmount || fields[i] == "amount"
	}
	if !hasName {
		return nil, []RowError{{Row: 1, Message: "No column is called Name, so the costs have no names."}}
	}
	if !hasAmount {
		return nil, []RowError{{Row: 1, Message: "No column is called Amount, so the costs have no amounts."}}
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
	row := importRow{
		details: CostDetails{Category: "other", Cadence: Monthly, Status: Running, Kind: Overhead, Amount: numeric.FromInt(0)},
		filled:  map[string]bool{},
	}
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
		lower := strings.ToLower(value)
		switch field {
		case "name":
			row.details.Name = value
		case "account":
			row.account = value
		case "client":
			row.client = value
		case "category":
			if !slices.Contains(categories, lower) {
				return row, fmt.Sprintf("Category %q isn't one of %s.", value, strings.Join(categories, ", "))
			}
			row.details.Category = lower
		case "amount":
			amount, ok := parseMoney(value)
			if !ok {
				return row, fmt.Sprintf("%q isn't an amount. Use 18.00 or $1,200.", value)
			}
			row.details.Amount = amount
		case "cadence":
			cadence, ok := cadenceAliases[lower]
			if !ok {
				return row, fmt.Sprintf("Cadence %q isn't one of monthly, yearly, or one-time.", value)
			}
			row.details.Cadence = cadence
		case "status":
			if !slices.Contains(statuses, lower) {
				return row, fmt.Sprintf("Status %q isn't one of running, proposed, planned, deferred, or cut.", value)
			}
			row.details.Status = Status(lower)
		case "kind":
			kind, ok := kindAliases[lower]
			if !ok {
				return row, fmt.Sprintf("Type %q isn't overhead or pass-through.", value)
			}
			row.details.Kind = kind
		case "notes":
			row.details.Notes = &text
		case "starts_on", "next_charge_on":
			day, ok := parseDay(value)
			if !ok {
				return row, fmt.Sprintf("%q isn't a date. Use 2027-03-31, 3/31/2027, or 2027-03.", value)
			}
			if field == "starts_on" {
				row.details.StartsOn = &day
			} else {
				row.details.NextChargeOn = &day
			}
		}
	}
	if row.details.Name == "" {
		return row, "The name is empty."
	}
	if !row.filled["amount"] {
		return row, "The amount is empty."
	}

	return row, ""
}

func parseMoney(text string) (numeric.Decimal, bool) {
	text = strings.ReplaceAll(strings.TrimPrefix(strings.TrimSpace(text), "$"), ",", "")
	amount, err := numeric.Parse(strings.TrimSpace(text))
	if err != nil || amount.Sign() < 0 {
		return numeric.Decimal{}, false
	}

	return amount.Round(2), true
}

var dayLayouts = []string{"2006-01-02", "1/2/2006", "01/02/2006", "1/2/06", "2006/01/02", "Jan 2, 2006", "January 2, 2006", "2-Jan-2006", "2006-01", "Jan 2006", "January 2006"}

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
