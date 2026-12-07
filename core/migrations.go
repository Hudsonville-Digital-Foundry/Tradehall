package core

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

var migrations = []db.Migration{
	{Name: "2026_12_02_000000_create_tradehall_core_tables", Run: createCoreTables},
	{Name: "2026_12_03_000000_create_activities_table", Run: createActivitiesTable},
	{Name: "2026_12_03_100000_create_settings_table", Run: createSettingsTable},
	{Name: "2026_12_06_000000_add_two_factor_columns", Run: addTwoFactorColumns},
	{Name: "2026_12_06_600000_create_custom_fields_tables", Run: createCustomFieldsTables},
	{Name: "2026_12_06_900000_create_pins_table", Run: createPinsTable},
	{Name: "2026_12_07_000000_create_user_preferences_table", Run: createUserPreferencesTable},
	{Name: "2026_12_07_100000_create_sent_emails_table", Run: createSentEmailsTable},
}

func createCoreTables(ctx context.Context) error {
	err := schema.Create(ctx, "clients", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Nullable()
		table.String("phone").Nullable()
		table.Text("notes").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "roles", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "role_permissions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("role_id").Constrained().CascadeOnDelete()
		table.String("permission")
		table.Timestamps()

		table.Unique("role_id", "permission")
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.ForeignID("client_id").Nullable().Constrained().NullOnDelete()
		table.ForeignID("role_id").Nullable().Constrained().NullOnDelete()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "billable_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.String("source")
		table.String("description")
		table.Decimal("quantity", 10, 2)
		table.Decimal("unit_price", 12, 2)
		table.Timestamp("billed_at").Nullable()
		table.String("billed_reference").Nullable()
		table.Timestamps()

		table.Index("client_id", "billed_at")
	})
}

func createActivitiesTable(ctx context.Context) error {
	return schema.Create(ctx, "activities", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("client_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("module")
		table.String("description")
		table.String("url").Nullable()
		table.Boolean("visible_to_client").Default(false)
		table.Timestamps()

		table.Index("client_id", "created_at")
	})
}

func createSettingsTable(ctx context.Context) error {
	err := schema.Create(ctx, "settings", func(table *schema.Blueprint) {
		table.ID()
		table.String("key").Unique()
		table.JSONB("value")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Timestamp("deactivated_at").Nullable()
	})
}

func addTwoFactorColumns(ctx context.Context) error {
	err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Text("two_factor_secret").Nullable()
		table.Text("two_factor_recovery_codes").Nullable()
		table.Timestamp("two_factor_confirmed_at").Nullable()
		table.BigInteger("two_factor_last_step").Nullable()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "roles", func(table *schema.Blueprint) {
		table.Boolean("requires_two_factor").Default(false)
	})
}

func createPinsTable(ctx context.Context) error {
	return schema.Create(ctx, "pins", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("href")
		table.Timestamps()

		table.Unique("user_id", "href")
	})
}

func createUserPreferencesTable(ctx context.Context) error {
	return schema.Create(ctx, "user_preferences", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("key")
		table.JSONB("value")
		table.Timestamps()

		table.Unique("user_id", "key")
	})
}

func createSentEmailsTable(ctx context.Context) error {
	return schema.Create(ctx, "sent_emails", func(table *schema.Blueprint) {
		table.ID()
		table.String("message_id").Unique()
		table.String("mailer")
		table.String("status")
		table.Text("error").Nullable()
		table.String("mailable")
		table.String("from_address")
		table.Text("to_addresses")
		table.Text("cc_addresses")
		table.Text("bcc_addresses")
		table.Text("reply_to")
		table.Text("subject")
		table.LongText("html").Nullable()
		table.LongText("text").Nullable()
		table.JSONB("attachments")
		table.Boolean("private").Default(false)
		table.Timestamps()

		table.Index("created_at")
	})
}

func createCustomFieldsTables(ctx context.Context) error {
	err := schema.Create(ctx, "custom_fields", func(table *schema.Blueprint) {
		table.ID()
		table.String("entity")
		table.String("key")
		table.String("label")
		table.String("type")
		table.JSONB("options").Nullable()
		table.Text("help").Nullable()
		table.Boolean("required").Default(false)
		table.Boolean("show_in_list").Default(false)
		table.Boolean("visible_to_client").Default(false)
		table.Integer("position").Default(0)
		table.Timestamps()

		table.Unique("entity", "key")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "custom_field_values", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("field_id").References("custom_fields").CascadeOnDelete()
		table.BigInteger("record_id")
		table.JSONB("value")
		table.Timestamps()

		table.Unique("field_id", "record_id")
		table.Index("record_id")
	})
}
