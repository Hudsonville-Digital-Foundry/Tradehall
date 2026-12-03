use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("mcp_clients", |table| {
            table.id();
            table.string("client_id").unique();
            table.string("name");
            table.json("redirect_uris");
            table.timestamps();
        })
        .await?;

    tx.schema()
        .create("mcp_authorization_codes", |table| {
            table.id();
            table.string("code_hash").unique();
            table.string("client_id");
            table.foreign_id("user_id").constrained().cascade_on_delete();
            table.text("redirect_uri");
            table.string("code_challenge");
            table.timestamp("expires_at");
            table.timestamp("used_at").nullable();
            table.timestamps();
        })
        .await?;

    tx.schema()
        .create("mcp_tokens", |table| {
            table.id();
            table.foreign_id("user_id").constrained().cascade_on_delete();
            table.string("name");
            table.string("client_id").nullable();
            table.string("token_hash").unique();
            table.string("refresh_hash").nullable().unique();
            table.timestamp("expires_at").nullable();
            table.timestamp("refresh_expires_at").nullable();
            table.timestamp("last_used_at").nullable();
            table.timestamp("revoked_at").nullable();
            table.timestamps();
        })
        .await
}
