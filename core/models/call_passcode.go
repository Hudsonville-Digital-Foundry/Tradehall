package models

import (
	"context"

	"go.laravel.com/hash"
	"go.laravel.com/model"
)

// staffWithCallPasscodes lists the active staff who have set a phone passcode.
func staffWithCallPasscodes(ctx context.Context) ([]User, error) {
	return model.Query[User]().
		WhereNull("client_id").
		WhereNull("deactivated_at").
		WhereNotNull("call_passcode").
		Get(ctx)
}

// CallPasscodesInUse is true once any active staff member has set a phone passcode, after which
// forwarded support calls ask for one.
func CallPasscodesInUse(ctx context.Context) (bool, error) {
	staff, err := staffWithCallPasscodes(ctx)
	return len(staff) > 0, err
}

// StaffForCallPasscode finds the active staff member whose phone passcode is digits, or nil.
func StaffForCallPasscode(ctx context.Context, digits string) (*User, error) {
	if digits == "" {
		return nil, nil
	}
	staff, err := staffWithCallPasscodes(ctx)
	if err != nil {
		return nil, err
	}
	for i := range staff {
		if staff[i].ChecksCallPasscode(digits) {
			return &staff[i], nil
		}
	}
	return nil, nil
}

// ChecksCallPasscode is true when digits is this user's phone passcode.
func (u User) ChecksCallPasscode(digits string) bool {
	return u.CallPasscode != nil && digits != "" && hash.Check(digits, *u.CallPasscode)
}
