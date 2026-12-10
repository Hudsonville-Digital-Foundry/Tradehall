package invoicing

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"tradehall/core/access"
	"tradehall/core/models"
	"tradehall/core/tools"
)

// invoiceResource and quoteResource are what grant conditions on invoicing permissions can test.
var (
	invoiceResource = access.Resource{Type: "invoice", Columns: map[string]string{"client_id": "client_id", "status": "status"}}
	quoteResource   = access.Resource{Type: "quote", Columns: map[string]string{"client_id": "client_id", "status": "status"}}
)

func (*Invoicing) Resources() []access.Resource {
	return []access.Resource{invoiceResource, quoteResource}
}

func invoiceRecord(invoice Invoice) access.Record {
	return access.Record{"client_id": invoice.ClientID, "status": string(invoice.Status)}
}

func quoteRecord(quote Quote) access.Record {
	return access.Record{"client_id": quote.ClientID, "status": string(quote.Status)}
}

func visibleInvoices(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Invoice]) *model.Builder[Invoice], error) {
	return access.Scope[Invoice](ctx, user, permission, invoiceResource)
}

func visibleQuotes(ctx context.Context, user *models.User, permission string) (func(*model.Builder[Quote]) *model.Builder[Quote], error) {
	return access.Scope[Quote](ctx, user, permission, quoteResource)
}

// staffInvoice loads the route's invoice for staff whose grants for the permission reach it.
func staffInvoice(r *web.Request, permission string) (Invoice, error) {
	invoice, err := model.FromRoute[Invoice](r, "invoice")
	if err != nil {
		return invoice, err
	}

	return invoice, access.AuthorizeRecord(r, models.CurrentUser(r), permission, invoiceRecord(invoice))
}

// staffQuote loads the route's quote for staff whose grants for the permission reach it.
func staffQuote(r *web.Request, permission string) (Quote, error) {
	quote, err := model.FromRoute[Quote](r, "quote")
	if err != nil {
		return quote, err
	}

	return quote, access.AuthorizeRecord(r, models.CurrentUser(r), permission, quoteRecord(quote))
}

// staffClient fails with a 404 unless the user's grants for the permission reach the client.
func staffClient(r *web.Request, permission string, clientID int64) error {
	allowed, err := access.MayUseForClient(r, models.CurrentUser(r), permission, clientID)
	if err != nil {
		return err
	}
	if !allowed {
		return &web.Error{Status: 404}
	}

	return nil
}

// toolClient is staffClient for a tool, after checking the client exists.
func toolClient(ctx context.Context, user *models.User, permission string, clientID int64) error {
	if _, err := model.Find[models.Client](ctx, clientID); db.IsNotFound(err) {
		return tools.NotFound("client")
	} else if err != nil {
		return err
	}
	if user == nil {
		return nil
	}
	allowed, err := access.MayUseForClient(ctx, user, permission, clientID)
	if err != nil {
		return err
	}
	if !allowed {
		return tools.NotFound("client")
	}

	return nil
}

// clientChoices are the clients the user may pick for new work under the permission.
func clientChoices(ctx context.Context, user *models.User, permission string) ([]models.Client, error) {
	scope, err := access.ScopeClients(ctx, user, permission)
	if err != nil {
		return nil, err
	}

	return model.Query[models.Client]().Scope(scope).Scope(models.Unarchived).OrderBy("name").Get(ctx)
}

// PortalAllows says whether a client contact's portal access reaches the invoice.
func PortalAllows(ctx context.Context, user *models.User, invoice Invoice) (bool, error) {
	if user.IsStaff() {
		return false, nil
	}

	return access.Allows(ctx, user, PortalInvoices, invoiceRecord(invoice))
}
