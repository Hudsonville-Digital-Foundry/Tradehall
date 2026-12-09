package models

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/model"
)

// ClientStaff assigns a staff member to a client, for grants narrowed to "Assigned clients".
// Assigning a client covers its sub-brands too.
type ClientStaff struct {
	ID        int64     `json:"id"`
	ClientID  int64     `json:"client_id"`
	UserID    int64     `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (ClientStaff) TableName() string { return "client_staff" }

// AssignedClientIDs are the clients the user is assigned to, with the sub-brands of each.
func AssignedClientIDs(ctx context.Context, u *User) ([]int64, error) {
	if !u.IsStaff() {
		return []int64{}, nil
	}
	cache, _ := ctx.Value(grantCacheKey{}).(*grantCache)
	if cache != nil {
		cache.mu.Lock()
		ids, ok := cache.assigned[u.ID]
		cache.mu.Unlock()
		if ok {
			return ids, nil
		}
	}

	ids, err := model.Query[ClientStaff]().WhereEq("user_id", u.ID).Pluck[int64](ctx, "client_id")
	if err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		subBrands, err := model.Query[Client]().WhereIn("parent_id", ids).Pluck[int64](ctx, "id")
		if err != nil {
			return nil, err
		}
		ids = append(ids, subBrands...)
	}
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	if ids == nil {
		ids = []int64{}
	}

	if cache != nil {
		cache.mu.Lock()
		cache.assigned[u.ID] = ids
		cache.mu.Unlock()
	}

	return ids, nil
}

// AssignedStaff are the staff assigned to a client, by name.
func AssignedStaff(ctx context.Context, clientID int64) ([]User, error) {
	ids, err := model.Query[ClientStaff]().WhereEq("client_id", clientID).Pluck[int64](ctx, "user_id")
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []User{}, nil
	}

	return model.Query[User]().WhereIn("id", ids).OrderBy("name").Get(ctx)
}
