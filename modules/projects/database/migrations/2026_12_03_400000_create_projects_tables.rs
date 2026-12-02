use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("projects", |table| {
            table.id();
            table.foreign_id("client_id").constrained().cascade_on_delete();
            table.string("name");
            table.text("description").nullable();
            table.string("status").default("active");
            table.date("due_on").nullable();
            table.timestamps();

            table.index(["client_id", "status"]);
        })
        .await?;

    tx.schema()
        .create("project_tasks", |table| {
            table.id();
            table.foreign_id("project_id").constrained().cascade_on_delete();
            table.string("title");
            table.string("status").default("todo");
            table.foreign_id("assignee_id").nullable().references("users").null_on_delete();
            table.date("due_on").nullable();
            table.boolean("visible_to_client").default(true);
            table.timestamps();

            table.index(["project_id", "status"]);
        })
        .await?;

    tx.schema()
        .create("project_milestones", |table| {
            table.id();
            table.foreign_id("project_id").constrained().cascade_on_delete();
            table.string("name");
            table.decimal("amount", 12, 2).default(0);
            table.date("due_on").nullable();
            table.timestamp("completed_at").nullable();
            table.foreign_id("billable_item_id").nullable().constrained().null_on_delete();
            table.timestamp("paid_at").nullable();
            table.timestamps();
        })
        .await
}
