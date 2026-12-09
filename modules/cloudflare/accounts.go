package cloudflare

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// Unreachable is a token that reaches no Cloudflare account Tradehall can sync. OnAccount says the
// entered account ID is at fault rather than the token.
type Unreachable struct {
	Message   string
	OnAccount bool
}

func (e *Unreachable) Error() string {
	return e.Message
}

const tokenNotAccepted = "Cloudflare doesn't accept this token. Check that it was copied whole and hasn't expired or been revoked."

// IsRefused says whether err is Cloudflare refusing a request, as opposed to not being reached.
func IsRefused(err error) bool {
	var r *Refused
	return errors.As(err, &r)
}

// Discover finds the accounts a token reaches, or confirms the one accountID names. Cloudflare only lists or names an account for a
// token with an account-level permission such as Account Settings Read, which the sync doesn't
// otherwise need, so without it the accounts come from the token's zones, or from the account ID
// entered once its registrations or zones prove the token reaches it.
func Discover(ctx context.Context, cf Client, accountID string) ([]Account, error) {
	if accountID != "" {
		account, err := reach(ctx, cf, accountID)
		if err != nil {
			return nil, err
		}
		return []Account{account}, nil
	}

	accounts, err := cf.Accounts(ctx)
	if err != nil && !IsRefused(err) {
		return nil, err
	}
	if len(accounts) > 0 {
		return accounts, nil
	}
	zones, err := cf.Zones(ctx, "")
	if err != nil && !IsRefused(err) {
		return nil, err
	}
	found := []Account{}
	for _, z := range zones {
		if z.Account.ID != "" && !slices.ContainsFunc(found, func(a Account) bool { return a.ID == z.Account.ID }) {
			found = append(found, Account{ID: z.Account.ID, Name: z.Account.Name})
		}
	}
	if len(found) > 0 {
		return found, nil
	}
	if !cf.Active(ctx, "") {
		return nil, &Unreachable{Message: tokenNotAccepted}
	}

	return nil, &Unreachable{Message: "Cloudflare didn't list an account for this token. A token without Account › Account Settings › Read can't list its accounts, and this one reaches no zones to find them through. Add that permission, or enter the account ID (the part after dash.cloudflare.com/ in the dashboard's address)."}
}

// reach confirms the token reaches one account and finds its name.
func reach(ctx context.Context, cf Client, accountID string) (Account, error) {
	account, err := cf.Account(ctx, accountID)
	if err == nil {
		return account, nil
	}
	if !IsRefused(err) {
		return Account{}, err
	}
	z, err := cf.FirstZone(ctx, accountID)
	if err != nil && !IsRefused(err) {
		return Account{}, err
	}
	if z != nil {
		name := z.Account.Name
		if name == "" {
			name = accountID
		}
		return Account{ID: accountID, Name: name}, nil
	}
	err = cf.ReadsRegistrar(ctx, accountID)
	if err == nil {
		return Account{ID: accountID, Name: accountID}, nil
	}
	if !IsRefused(err) {
		return Account{}, err
	}
	if !cf.Active(ctx, accountID) {
		return Account{}, &Unreachable{Message: tokenNotAccepted}
	}

	return Account{}, &Unreachable{OnAccount: true, Message: fmt.Sprintf("This token can't read registrations or zones in account %s. Check the account ID, and give the token Account › Registrar Domains › Read or Zone › Zone › Read on that account.", accountID)}
}
