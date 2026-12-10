package profile

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/actions"
	"tradehall/core/models"
)

type ProfileForm struct {
	Name  string `json:"name"`
	Email string `json:"email" transform:"lowercase"`
	// CurrentPassword is only needed when the email changes, since the email is how the account logs in.
	CurrentPassword *string `json:"current_password"`
	// Phone and ReplyChannel are a client contact's own, for how they hear back on tickets.
	Phone        *string             `json:"phone"`
	ReplyChannel models.ReplyChannel `json:"reply_channel"`
	// CallPasscode is staff's new phone passcode, left blank to keep the one they have.
	CallPasscode       *string `json:"call_passcode"`
	RemoveCallPasscode bool    `json:"remove_call_passcode"`
}

func (f *ProfileForm) Rules(r *web.Request) (validation.Rules, error) {
	user := models.CurrentUser(r)

	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[models.User]().Ignore(user.ID)),
		rule.Field(&f.Phone, rule.Max(50)),
		rule.Field(&f.CallPasscode, rule.DigitsBetween(4, 8)),
	), nil
}

type profile struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	// Contact is set for client logins, which choose how they hear back on tickets.
	Contact *contactPrefs `json:"contact"`
	// HasCallPasscode is set for staff, true once they have a phone passcode.
	HasCallPasscode *bool `json:"has_call_passcode"`
}

type contactPrefs struct {
	Phone        string              `json:"phone"`
	ReplyChannel models.ReplyChannel `json:"reply_channel"`
}

func Edit(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	shown := profile{Name: user.Name, Email: user.Email}
	if user.IsStaff() {
		has := user.CallPasscode != nil
		shown.HasCallPasscode = &has
	}
	if user.ClientID != nil {
		prefs := contactPrefs{ReplyChannel: models.ReplyByEmail}
		contact, err := model.Query[models.ClientContact]().WhereEq("user_id", user.ID).First(r)
		if err != nil && !db.IsNotFound(err) {
			return web.Fail(err)
		}
		if err == nil {
			prefs.ReplyChannel = contact.ReplyChannel
			if contact.Phone != nil {
				prefs.Phone = *contact.Phone
			}
		}
		shown.Contact = &prefs
	}

	return inertia.Render("Settings/Profile", inertia.Props{"profile": shown})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[ProfileForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if form.Email != user.Email && (form.CurrentPassword == nil || !auth.CheckPassword(r, *form.CurrentPassword)) {
		return web.Invalid("current_password", "Enter your current password to change your email.")
	}
	if user.ClientID != nil {
		if form.ReplyChannel == "" {
			form.ReplyChannel = models.ReplyByEmail
		}
		if !form.ReplyChannel.Valid() {
			return web.Invalid("reply_channel", "Choose email or text.")
		}
		if form.ReplyChannel == models.ReplyByText && !(models.ClientContact{Phone: form.Phone}).HasMobile() {
			return web.Invalid("phone", "Enter a mobile number to hear back by text.")
		}
	}

	// The passcode is written by table, since the signed-in user may not carry the stored one.
	passcode := db.Values{}
	if user.IsStaff() {
		switch {
		case form.CallPasscode != nil && *form.CallPasscode != "":
			if other, err := models.StaffForCallPasscode(r, *form.CallPasscode); err != nil {
				return web.Fail(err)
			} else if other != nil && other.ID != user.ID {
				return web.Invalid("call_passcode", "Someone else uses that passcode. Pick another.")
			}
			hashed, err := hash.Make(r, *form.CallPasscode)
			if err != nil {
				return web.Fail(err)
			}
			passcode["call_passcode"] = hashed
		case form.RemoveCallPasscode:
			passcode["call_passcode"] = nil
		}
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		if err := model.Update(ctx, user, db.Values{"name": form.Name, "email": form.Email}); err != nil {
			return err
		}
		if len(passcode) > 0 {
			if _, err := db.Table("users").WhereEq("id", user.ID).Update(ctx, passcode); err != nil {
				return err
			}
		}
		if user.ClientID == nil {
			return nil
		}
		if err := actions.SyncContact(ctx, user); err != nil {
			return err
		}
		var phone *string
		if form.Phone != nil && *form.Phone != "" {
			phone = form.Phone
		}
		_, err := db.Table("client_contacts").WhereEq("user_id", user.ID).Update(ctx, db.Values{
			"phone": phone, "reply_channel": form.ReplyChannel, "updated_at": date.Now(ctx),
		})

		return err
	})
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Profile saved.")

	return web.Redirect("/settings/profile")
}
