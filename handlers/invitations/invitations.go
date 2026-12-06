package invitations

import (
	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/actions"
)

type AcceptInvitation struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (f *AcceptInvitation) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required),
		rule.Field(&f.Password, rule.Required, rule.Password, hash.Password, rule.Confirmed),
	)
}

type invitee struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func Show(r *web.Request) *web.Response {
	token := r.PathValue("token")

	user, err := actions.Invitee(r, token)
	if err != nil {
		return web.Fail(err)
	}

	var shown *invitee
	if user != nil {
		shown = &invitee{Name: user.Name, Email: user.Email}
	}

	return inertia.Render("Auth/AcceptInvitation", inertia.Props{"token": token, "invitee": shown})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[AcceptInvitation]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := actions.Invitee(r, form.Token)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Invalid("token", "This invitation has expired. Ask for a new one.")
	}

	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.AcceptInvitation(r, user, form.Token, hashed); err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("home")
}
