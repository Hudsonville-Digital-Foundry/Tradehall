package onepassword

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/activity"
	"tradehall/core/catalog"
	"tradehall/core/models"
	"tradehall/modules/agreements"
)

// Details are what staff enter about an account. An empty ClientSecret keeps the saved one.
type Details struct {
	Name              string
	SignInAddress     *string
	Region            Region
	Plan              Plan
	AccountUUID       *string
	OAuthClientID     *string
	ClientSecret      string
	Seats             int
	Billing           Cycle
	RenewsOn          *date.Date
	Cost              *numeric.Decimal
	AgreementID       *int64
	BillsAs           BillsAs
	Line              *string
	SeatsFollowActive bool
	Notes             *string
}

// Problem is a detail that can't be saved, named by its field.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

var accountUUID = regexp.MustCompile(`^[A-Z0-9]{26}$`)

// normalize tidies what staff typed and says what can't be saved.
func (d *Details) normalize() error {
	d.Name = strings.TrimSpace(d.Name)
	d.SignInAddress = lowerNil(d.SignInAddress)
	if d.SignInAddress != nil {
		trimmed := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(*d.SignInAddress, "https://"), "http://"), "/")
		d.SignInAddress = &trimmed
	}
	d.AccountUUID = blankNil(d.AccountUUID)
	if d.AccountUUID != nil {
		upper := strings.ToUpper(*d.AccountUUID)
		d.AccountUUID = &upper
	}
	d.OAuthClientID = blankNil(d.OAuthClientID)
	d.ClientSecret = strings.TrimSpace(d.ClientSecret)
	d.Notes, d.Line = blankNil(d.Notes), blankNil(d.Line)
	if _, ok := regions[d.Region]; !ok {
		d.Region = "com"
	}
	if !slices.Contains(cycles, string(d.Billing)) {
		d.Billing = "monthly"
	}
	if !slices.Contains(billsAs, string(d.BillsAs)) || d.AgreementID == nil {
		d.BillsAs = NotBilled
	}
	if d.BillsAs == NotBilled {
		d.AgreementID = nil
	}
	if d.BillsAs != AsLine {
		d.Line = nil
	}
	d.Seats = max(d.Seats, 0)

	switch {
	case d.Name == "" || len(d.Name) > 255:
		return &Problem{"name", "Give the account a name, 255 characters at most."}
	case !slices.Contains(plans, string(d.Plan)):
		return &Problem{"plan", "Pick Teams, Business, or Enterprise."}
	case d.AccountUUID != nil && !accountUUID.MatchString(*d.AccountUUID):
		return &Problem{"account_uuid", "The account ID is 26 letters and digits, such as WX52YXL2MVEPBK43P3R4XMWKXI."}
	case d.OAuthClientID != nil && len(*d.OAuthClientID) > 64:
		return &Problem{"oauth_client_id", "That client ID is too long; copy it from the OAuth application's page."}
	case d.Cost != nil && d.Cost.Sign() < 0:
		return &Problem{"cost", "The cost can't be negative."}
	}

	return nil
}

func (d Details) values() db.Values {
	return db.Values{
		"name": d.Name, "sign_in_address": d.SignInAddress, "region": string(d.Region), "plan": string(d.Plan),
		"account_uuid": d.AccountUUID, "oauth_client_id": d.OAuthClientID, "seats": d.Seats, "billing": string(d.Billing),
		"renews_on": d.RenewsOn, "cost": d.Cost, "agreement_id": d.AgreementID, "bills_as": string(d.BillsAs), "line": d.Line,
		"seats_follow_active": d.SeatsFollowActive, "notes": d.Notes,
	}
}

// CheckBilling says what's wrong with where an account's seats are billed, if anything.
func CheckBilling(ctx context.Context, clientID int64, details Details) error {
	if err := details.normalize(); err != nil {
		return err
	}
	if details.AgreementID == nil || details.BillsAs == NotBilled {
		return nil
	}
	current, err := agreements.Active(ctx, clientID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(current, func(a agreements.Agreement) bool { return a.ID == *details.AgreementID })
	if i < 0 {
		return &Problem{"agreement_id", "Pick one of the client's current agreements."}
	}
	line := ""
	if details.BillsAs == AsLine {
		if details.Line == nil {
			return &Problem{"line", "Name the agreement's add-on that bills these seats."}
		}
		line = *details.Line
	}
	_, _, err = agreements.Seats(ctx, current[i].ID, line)
	switch {
	case errors.Is(err, agreements.ErrNoSuchLine):
		return &Problem{"line", fmt.Sprintf("The %s agreement has no add-on called %q.", current[i].Name, line)}
	case errors.Is(err, agreements.ErrFlatPrice):
		return &Problem{"bills_as", fmt.Sprintf("The %s agreement has a flat price, so bill the seats as one of its add-ons.", current[i].Name)}
	}

	return err
}

// Saved is what saving an account did.
type Saved struct {
	Account Account `json:"account"`
	// Billed says the agreement's count was changed to match the seats.
	Billed bool `json:"agreement_updated"`
}

// Add records a client's 1Password account. Check the details with CheckBilling first.
func Add(ctx context.Context, clientID int64, details Details, by *models.User) (Saved, error) {
	if err := details.normalize(); err != nil {
		return Saved{}, err
	}
	values := details.values()
	if details.ClientSecret != "" {
		secret, err := crypt.EncryptString(ctx, details.ClientSecret)
		if err != nil {
			return Saved{}, err
		}
		values["client_secret"] = secret
	}
	now := date.Now(ctx)
	values["client_id"], values["created_at"], values["updated_at"] = clientID, now, now
	var saved Saved
	err := db.Transaction(ctx, func(ctx context.Context) error {
		id, err := db.Table("onepassword_accounts").InsertGetID(ctx, values)
		if err != nil {
			return err
		}
		if saved.Account, err = findAccount(ctx, id); err != nil {
			return err
		}
		if saved.Billed, err = bill(ctx, saved.Account, by); err != nil {
			return err
		}
		if err := record(ctx, saved.Account, by, "Added the 1Password account "+saved.Account.Name+"."); err != nil {
			return err
		}

		return catalog.Publish(ctx, "onepassword.account_added", &saved.Account.ClientID, map[string]any{"account": payload(saved.Account)})
	})

	return saved, err
}

// Change saves new details. A new account ID, client ID, or secret means the next sync connects
// again. When the seats bill an agreement, the agreement's count follows them from its next bill.
func Change(ctx context.Context, account Account, details Details, by *models.User) (Saved, error) {
	if err := details.normalize(); err != nil {
		return Saved{}, err
	}
	values := details.values()
	values["updated_at"] = date.Now(ctx)
	if details.ClientSecret != "" {
		secret, err := crypt.EncryptString(ctx, details.ClientSecret)
		if err != nil {
			return Saved{}, err
		}
		values["client_secret"] = secret
	}
	if details.ClientSecret != "" || deref(details.AccountUUID) != deref(account.AccountUUID) ||
		deref(details.OAuthClientID) != deref(account.OAuthClientID) || details.Region != account.Region {
		values["connected_at"] = nil
	}
	var saved Saved
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("onepassword_accounts").WhereEq("id", account.ID).Update(ctx, values); err != nil {
			return err
		}
		var err error
		if saved.Account, err = findAccount(ctx, account.ID); err != nil {
			return err
		}
		if saved.Billed, err = bill(ctx, saved.Account, by); err != nil {
			return err
		}

		return seatsChanged(ctx, saved.Account, account.Seats, by)
	})

	return saved, err
}

// MoveTo gives an account to another client. Its seats stop billing an agreement, since the
// agreement belongs to the old client.
func MoveTo(ctx context.Context, account Account, clientID int64) (Account, error) {
	_, err := db.Table("onepassword_accounts").WhereEq("id", account.ID).Update(ctx, db.Values{
		"client_id": clientID, "agreement_id": nil, "bills_as": string(NotBilled), "line": nil, "updated_at": date.Now(ctx),
	})
	if err != nil {
		return account, err
	}

	return findAccount(ctx, account.ID)
}

// Remove deletes an account and its synced users. The agreement keeps billing what it does.
func Remove(ctx context.Context, account Account) error {
	return model.Delete(ctx, &account)
}

// bill sets the agreement the account's seats bill to its seats, and says whether that changed it.
func bill(ctx context.Context, account Account, by *models.User) (bool, error) {
	if account.AgreementID == nil || account.BillsAs == NotBilled {
		return false, nil
	}

	return agreements.SetSeats(ctx, *account.AgreementID, deref(account.Line), account.Seats, by)
}

func seatsChanged(ctx context.Context, account Account, before int, by *models.User) error {
	if before == account.Seats {
		return nil
	}
	if err := record(ctx, account, by, fmt.Sprintf("%s: 1Password seats %d to %d.", account.Name, before, account.Seats)); err != nil {
		return err
	}

	return catalog.Publish(ctx, "onepassword.seats_changed", &account.ClientID, map[string]any{"account": payload(account), "seats_before": before})
}

func record(ctx context.Context, account Account, by *models.User, description string) error {
	entry := activity.Entry{ClientID: account.ClientID, Module: "onepassword", Description: description, URL: accountPath(account)}
	if by != nil {
		entry.UserID = &by.ID
	}
	_, err := activity.Record(ctx, entry)

	return err
}

func payload(a Account) map[string]any {
	return map[string]any{
		"id": a.ID, "client_id": a.ClientID, "name": a.Name, "sign_in_address": a.SignInAddress, "plan": a.Plan,
		"seats": a.Seats, "active_users": a.ActiveUsers, "agreement_id": a.AgreementID, "bills_as": a.BillsAs, "line": a.Line,
		"path": accountPath(a),
	}
}

func accountPath(a Account) string {
	return fmt.Sprintf("/1password/%d", a.ID)
}

func detailsOf(a Account) Details {
	return Details{
		Name: a.Name, SignInAddress: a.SignInAddress, Region: a.Region, Plan: a.Plan, AccountUUID: a.AccountUUID,
		OAuthClientID: a.OAuthClientID, Seats: a.Seats, Billing: a.Billing, RenewsOn: a.RenewsOn, Cost: a.Cost,
		AgreementID: a.AgreementID, BillsAs: a.BillsAs, Line: a.Line, SeatsFollowActive: a.SeatsFollowActive, Notes: a.Notes,
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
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

func lowerNil(s *string) *string {
	s = blankNil(s)
	if s == nil {
		return nil
	}
	lower := strings.ToLower(*s)

	return &lower
}
