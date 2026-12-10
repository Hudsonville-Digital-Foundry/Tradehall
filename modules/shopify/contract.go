package shopify

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/modules/contracts"
)

// ErrUnsigned is returned when a share is approved for a store without a signed contract, so
// nothing is billed on a handshake.
var ErrUnsigned = errors.New("the store needs a signed revenue share contract before a share can be billed: link one on the store")

// Contract is the store's linked contract, if it has one.
func Contract(ctx context.Context, store Store) (*contracts.Contract, error) {
	if store.ContractID == nil {
		return nil, nil
	}
	contract, err := model.Find[contracts.Contract](ctx, *store.ContractID)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &contract, err
}

// Signed says whether the store's contract has been signed.
func signed(ctx context.Context, store Store) (bool, error) {
	contract, err := Contract(ctx, store)

	return contract != nil && contract.Status == contracts.Signed, err
}

// contractSummary is what pages and tools show of the store's contract.
func contractSummary(ctx context.Context, store Store) (map[string]any, error) {
	contract, err := Contract(ctx, store)
	if err != nil || contract == nil {
		return nil, err
	}

	return map[string]any{
		"id": contract.ID, "number": contract.Number, "title": contract.Title, "status": contract.Status, "signed_at": contract.SignedAt,
	}, nil
}
