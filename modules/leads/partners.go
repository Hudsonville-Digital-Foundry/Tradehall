package leads

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/markdown"
	"tradehall/core/models"
)

type PartnerForm struct {
	Name    string  `json:"name"`
	Company *string `json:"company"`
	Kind    string  `json:"kind"`
	Email   *string `json:"email"`
	Phone   *string `json:"phone"`
	Notes   *string `json:"notes"`
}

func (f *PartnerForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Company, rule.Max(255)),
		rule.Field(&f.Kind, rule.Required, rule.In(partnerKinds...)),
		rule.Field(&f.Email, rule.Email, rule.Max(255)),
		rule.Field(&f.Phone, rule.Max(50)),
		rule.Field(&f.Notes, rule.Max(20_000)),
	)
}

func (f PartnerForm) values() db.Values {
	return db.Values{"name": f.Name, "company": f.Company, "kind": f.Kind, "email": f.Email, "phone": f.Phone, "notes": f.Notes}
}

// AddPartner saves a new referral partner.
func AddPartner(ctx context.Context, form PartnerForm) (Partner, error) {
	partner := Partner{Name: form.Name, Company: form.Company, Kind: form.Kind, Email: form.Email, Phone: form.Phone, Notes: form.Notes}
	err := model.Create(ctx, &partner)

	return partner, err
}

func partnerPath(partner Partner) string {
	return fmt.Sprintf("/referral-partners/%d", partner.ID)
}

type partnerRow struct {
	Partner
	Stats PartnerStats `json:"stats"`
}

func partnersIndex(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewLeads); err != nil {
		return web.Fail(err)
	}
	partners, err := model.Query[Partner]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	stats, err := StatsByPartner(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := []partnerRow{}
	for _, partner := range partners {
		rows = append(rows, partnerRow{Partner: partner, Stats: stats[partner.ID]})
	}
	canManage, err := user.Can(r, manageLeads)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Leads/Partners/Index", inertia.Props{"partners": rows, "can_manage": canManage})
}

func partnersCreate(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageLeads); err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Leads/Partners/Form", inertia.Props{"partner": nil})
}

func partnersStore(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageLeads); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[PartnerForm]()
	if err != nil {
		return web.Fail(err)
	}
	partner, err := AddPartner(r, input)
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", partner.Name+" added.")

	return web.Redirect(partnerPath(partner))
}

func partnersShow(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := access.Authorize(r, user, viewLeads); err != nil {
		return web.Fail(err)
	}
	partner, err := model.FromRoute[Partner](r, "partner")
	if err != nil {
		return web.Fail(err)
	}
	referred, err := model.Query[Lead]().With("client").WhereEq("partner_id", partner.ID).OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	stats, err := StatsByPartner(r)
	if err != nil {
		return web.Fail(err)
	}
	canManage, err := user.Can(r, manageLeads)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Leads/Partners/Show", inertia.Props{
		"partner":    partner,
		"notes_html": markdown.NoteOf(partner.Notes),
		"stats":      stats[partner.ID],
		"leads":      referred,
		"can_manage": canManage,
	})
}

func partnersEdit(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageLeads); err != nil {
		return web.Fail(err)
	}
	partner, err := model.FromRoute[Partner](r, "partner")
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Leads/Partners/Form", inertia.Props{"partner": partner})
}

func partnersUpdate(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageLeads); err != nil {
		return web.Fail(err)
	}
	partner, err := model.FromRoute[Partner](r, "partner")
	if err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[PartnerForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &partner, input.values()); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Partner saved.")

	return web.Redirect(partnerPath(partner))
}

// partnersDestroy deletes a partner. Their leads stay, without the referral.
func partnersDestroy(r *web.Request) *web.Response {
	if err := access.Authorize(r, models.CurrentUser(r), manageLeads); err != nil {
		return web.Fail(err)
	}
	partner, err := model.FromRoute[Partner](r, "partner")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &partner); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", partner.Name+" deleted.")

	return web.Redirect("/referral-partners")
}
