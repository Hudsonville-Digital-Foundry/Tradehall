use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("settings", |table| {
            table.id();
            table.string("key").unique();
            table.jsonb("value");
            table.timestamps();
        })
        .await?;

    tx.schema()
        .alter("users", |table| {
            table.timestamp("deactivated_at").nullable();
        })
        .await
}
