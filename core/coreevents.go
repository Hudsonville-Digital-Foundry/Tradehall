package core

import (
	"context"

	"go.laravel.com/model"

	"tradehall/core/catalog"
	"tradehall/core/models"
)

func coreEvents() []catalog.Kind {
	return []catalog.Kind{
		{
			Key:         "core.client_created",
			Module:      "core",
			Label:       "Client added",
			Description: "A client business was added, by staff, an agent, or an automation.",
			Example:     map[string]any{"client": exampleClient()},
		},
		{
			Key:         "core.contact_joined",
			Module:      "core",
			Label:       "Contact joined the portal",
			Description: "A client's contact accepted their invitation and set a password.",
			Example: map[string]any{
				"client":  exampleClient(),
				"contact": map[string]any{"id": 12, "name": "Dana Whitfield", "email": "dana@lakeshore.test"},
			},
		},
	}
}

func exampleClient() map[string]any {
	return map[string]any{
		"id": 7, "name": "Lakeshore Insurance Agency", "email": "office@lakeshore.test", "phone": "616-555-0142",
	}
}

// CreateClient adds a client and announces it.
func CreateClient(ctx context.Context, client *models.Client) error {
	if err := model.Create(ctx, client); err != nil {
		return err
	}

	return catalog.Publish(ctx, "core.client_created", &client.ID, map[string]any{"client": client})
}
