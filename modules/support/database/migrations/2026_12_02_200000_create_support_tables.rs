use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("tickets", |table| {
            table.id();
            table.foreign_id("client_id").constrained().cascade_on_delete();
            table.foreign_id("user_id").constrained().cascade_on_delete();
            table.foreign_id("assignee_id").nullable().references("users").null_on_delete();
            table.string("subject");
            table.string("status").default("open");
            table.string("priority").default("normal");
            table.timestamp("last_reply_at").nullable();
            table.timestamps();

            table.index(["status", "last_reply_at"]);
            table.index(["client_id", "status"]);
        })
        .await?;

    tx.schema()
        .create("ticket_replies", |table| {
            table.id();
            table.foreign_id("ticket_id").constrained().cascade_on_delete();
            table.foreign_id("user_id").constrained().cascade_on_delete();
            table.text("body");
            table.boolean("internal").default(false);
            table.timestamps();
        })
        .await
}
