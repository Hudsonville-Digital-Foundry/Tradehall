package clientcontacts

import (
	"errors"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/actions"
	"tradehall/core/access"
	"tradehall/core/models"
)

type ContactForm struct {
	Name      string  `json:"name"`
	Title     *string `json:"title"`
	Email     *string `json:"email"`
	Phone     *string `json:"phone"`
	Notes     *string `json:"notes"`
	IsPrimary bool    `json:"is_primary"`
	IsBilling bool    `json:"is_billing"`
	Portal    bool    `json:"portal"`

	ReplyChannel models.ReplyChannel `json:"reply_channel"`
}

func (f *ContactForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Title, rule.Max(255)),
		rule.Field(&f.Email, rule.Email, rule.Max(255)),
		rule.Field(&f.Phone, rule.Max(50)),
		rule.Field(&f.Notes, rule.Max(5000)),
	)
}

func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, "clients.manage"); err != nil {
		return web.Fail(err)
	}
	client, err := model.FromRoute[models.Client](r, "client")
	if err != nil {
		return web.Fail(err)
	}
	if err := access.AuthorizeClientRecord(r, user, client, "clients.manage"); err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ContactForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Portal {
		if err := access.Authorize(r, user, access.Users); err != nil {
			return web.Fail(err)
		}
	}

	contact := models.ClientContact{ClientID: client.ID}
	fill(&contact, form)
	if err := actions.SaveContact(r, &contact, form.Portal, user); err != nil {
		return failed(err)
	}

	toast := "Added " + contact.Name + "."
	if form.Portal {
		toast = "Added " + contact.Name + " and emailed them a portal invitation."
	}
	inertia.Flash(r, "toast", toast)

	return web.Back()
}

func Update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, "clients.manage"); err != nil {
		return web.Fail(err)
	}
	contact, err := Find(r, "clients.manage")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ContactForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Portal != contact.HasPortal() {
		if err := access.Authorize(r, user, access.Users); err != nil {
			return web.Fail(err)
		}
	}

	invited := form.Portal && !contact.HasPortal()
	fill(&contact, form)
	if err := actions.SaveContact(r, &contact, form.Portal, user); err != nil {
		return failed(err)
	}

	toast := "Saved " + contact.Name + "."
	if invited {
		toast = "Saved " + contact.Name + " and emailed them a portal invitation."
	}
	inertia.Flash(r, "toast", toast)

	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, "clients.manage"); err != nil {
		return web.Fail(err)
	}
	contact, err := Find(r, "clients.manage")
	if err != nil {
		return web.Fail(err)
	}
	if contact.HasPortal() {
		if err := access.Authorize(r, user, access.Users); err != nil {
			return web.Fail(err)
		}
	}

	if err := actions.RemoveContact(r, &contact); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Removed "+contact.Name+".")

	return web.Back()
}

// Find loads the contact the route names, which must belong to the route's client, one the user
// may use the permission on.
func Find(r *web.Request, permission string) (models.ClientContact, error) {
	contact, err := model.FromRoute[models.ClientContact](r, "contact")
	if err != nil {
		return contact, err
	}
	clientID, err := r.PathInt("client")
	if err != nil || contact.ClientID != int64(clientID) {
		return contact, &web.Error{Status: http.StatusNotFound}
	}
	client, err := model.Find[models.Client](r, contact.ClientID)
	if err != nil {
		return contact, err
	}
	if err := access.AuthorizeClientRecord(r, models.CurrentUser(r), client, permission); err != nil {
		return contact, err
	}
	if contact.UserID != nil {
		account, err := model.Find[models.User](r, *contact.UserID)
		if err != nil {
			return contact, err
		}
		contact.User = &account
	}

	return contact, nil
}

func fill(contact *models.ClientContact, form ContactForm) {
	contact.Name = form.Name
	contact.Title = blankToNil(form.Title)
	contact.Email = blankToNil(form.Email)
	contact.Phone = blankToNil(form.Phone)
	contact.Notes = blankToNil(form.Notes)
	contact.IsPrimary = form.IsPrimary
	contact.IsBilling = form.IsBilling
	contact.ReplyChannel = form.ReplyChannel
}

func blankToNil(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}

	return value
}

func failed(err error) *web.Response {
	var problem *actions.ContactProblem
	if errors.As(err, &problem) {
		return web.Invalid(problem.Field, problem.Message)
	}

	return web.Fail(err)
}
