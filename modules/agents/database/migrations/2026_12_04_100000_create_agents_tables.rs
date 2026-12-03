use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("agents", |table| {
            table.id();
            table.string("name");
            table.text("description").nullable();
            table.foreign_id("user_id").unique().constrained();
            table.string("model");
            table.string("effort").default("medium");
            table.text("instructions");
            table.json("tools").default("[]");
            table.json("signals").default("[]");
            table.string("intake_key").nullable().unique();
            table.boolean("active").default(true);
            table.timestamps();
        })
        .await?;

    tx.schema()
        .create("agent_runs", |table| {
            table.id();
            table.foreign_id("agent_id").constrained().cascade_on_delete();
            table.string("trigger");
            table.string("signal_key").nullable();
            table.foreign_id("client_id").nullable().constrained().null_on_delete();
            table.foreign_id("started_by").nullable().references("users").null_on_delete();
            table.text("input");
            table.string("status").default("queued");
            table.json("transcript").default("[]");
            table.text("output").nullable();
            table.text("error").nullable();
            table.integer("input_tokens").default(0);
            table.integer("output_tokens").default(0);
            table.timestamp("started_at").nullable();
            table.timestamp("finished_at").nullable();
            table.timestamps();

            table.index(["agent_id", "created_at"]);
        })
        .await?;

    tx.schema()
        .create("agent_actions", |table| {
            table.id();
            table.foreign_id("agent_run_id").constrained().cascade_on_delete();
            table.foreign_id("agent_id").constrained().cascade_on_delete();
            table.string("tool");
            table.json("arguments");
            table.string("status").default("pending");
            table.json("result").nullable();
            table.foreign_id("decided_by").nullable().references("users").null_on_delete();
            table.timestamp("decided_at").nullable();
            table.timestamps();

            table.index(["status", "created_at"]);
        })
        .await
}
