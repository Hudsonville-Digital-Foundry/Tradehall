use app::models::Client;
use app::testing::{owner, staff_with};
use laravel::numeric::Decimal;
use laravel::prelude::*;
use laravel::testing::prelude::*;
use laravel::time::civil::{Date, date};
use tradehall_invoicing::models::{Interval, Invoice, RecurringInvoice};
use tradehall_invoicing::recurring::{self, Plan, PlanLine};

#[laravel::test]
async fn staff_schedule_a_recurring_invoice(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let client = Client::factory().create().await?;

    app.post(format!("/clients/{}/recurring", client.id))
        .acting_as(&user)
        .form([
            ("interval", "monthly"),
            ("starts_on", "2027-01-01"),
            ("due_days", "15"),
            ("lines[0][description]", "Managed IT, 5 seats"),
            ("lines[0][quantity]", "5"),
            ("lines[0][unit_price]", "45.00"),
        ])
        .await
        .assert_redirect();

    let plan = RecurringInvoice::first_where(RecurringInvoice::client_id.eq(client.id))
        .await?
        .expect("a plan");
    assert_eq!(plan.interval, Interval::Monthly);
    assert_eq!(plan.next_on, date(2027, 1, 1));
    assert!(plan.active);
    app.assert_database_count("recurring_invoice_lines", 1).await;

    Ok(())
}

#[laravel::test]
async fn viewers_cannot_schedule_or_stop_plans(app: Application) -> laravel::Result<()> {
    let user = staff_with(&["invoicing.invoices.view"]).await?;
    let client = Client::factory().create().await?;
    let plan = plan_for(&client, Interval::Monthly, date(2027, 1, 1), None).await?;

    app.get(format!("/clients/{}/recurring/create", client.id))
        .acting_as(&user)
        .await
        .assert_forbidden();
    app.delete(format!("/recurring/{}", plan.id))
        .acting_as(&user)
        .await
        .assert_forbidden();

    Ok(())
}

#[laravel::test]
async fn a_due_plan_issues_an_invoice_and_moves_to_next_month(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    let plan = plan_for(&client, Interval::Monthly, date(2027, 1, 31), None).await?;

    let issued = recurring::issue_due(date(2027, 1, 31)).await?;

    assert_eq!(issued.len(), 1);
    assert_eq!(issued[0].issued_on, date(2027, 1, 31));
    assert_eq!(issued[0].due_on, date(2027, 3, 2));
    assert_eq!(issued[0].total, decimal("225.00"));
    assert_eq!(issued[0].recurring_invoice_id, Some(plan.id));
    assert_eq!(
        RecurringInvoice::find_or_fail(plan.id).await?.next_on,
        date(2027, 2, 28)
    );

    assert!(recurring::issue_due(date(2027, 1, 31)).await?.is_empty());
    app.assert_database_count("invoices", 1).await;

    recurring::issue_due(date(2027, 2, 28)).await?;
    assert_eq!(
        RecurringInvoice::find_or_fail(plan.id).await?.next_on,
        date(2027, 3, 31)
    );

    Ok(())
}

#[laravel::test]
async fn missed_periods_are_caught_up(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    plan_for(&client, Interval::Monthly, date(2027, 1, 1), None).await?;

    let issued = recurring::issue_due(date(2027, 3, 15)).await?;

    let dates: Vec<Date> = issued.iter().map(|invoice| invoice.issued_on).collect();
    assert_eq!(dates, [date(2027, 1, 1), date(2027, 2, 1), date(2027, 3, 1)]);
    let _ = app;

    Ok(())
}

#[laravel::test]
async fn a_plan_stops_after_its_end_date(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    let plan = plan_for(&client, Interval::Quarterly, date(2027, 1, 1), Some(date(2027, 6, 30))).await?;

    let issued = recurring::issue_due(date(2028, 1, 1)).await?;

    assert_eq!(issued.len(), 2);
    assert!(!RecurringInvoice::find_or_fail(plan.id).await?.active);
    let _ = app;

    Ok(())
}

#[laravel::test]
async fn stopped_plans_issue_nothing(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let client = Client::factory().create().await?;
    let plan = plan_for(&client, Interval::Monthly, date(2027, 1, 1), None).await?;

    app.delete(format!("/recurring/{}", plan.id))
        .acting_as(&user)
        .await
        .assert_redirect();

    assert!(recurring::issue_due(date(2027, 6, 1)).await?.is_empty());

    Ok(())
}

#[laravel::test]
async fn the_scheduled_command_issues_todays_invoices(app: Application) -> laravel::Result<()> {
    let client = Client::factory().create().await?;
    plan_for(&client, Interval::Monthly, laravel::now().date(), None).await?;

    app.command("invoicing:recur")
        .await
        .assert_successful()
        .assert_error_output_contains("Issued 1 recurring invoice(s).");

    assert_eq!(Invoice::query().count().await?, 1);

    Ok(())
}

#[laravel::test]
async fn monthly_revenue_spreads_longer_plans_across_months(app: Application) -> laravel::Result<()> {
    let user = owner().await?;
    let client = Client::factory().create().await?;
    plan_for(&client, Interval::Monthly, date(2027, 1, 1), None).await?;
    plan_for(&client, Interval::Yearly, date(2027, 1, 1), None).await?;

    assert_eq!(recurring::monthly_revenue().await?, decimal("243.75"));

    app.get("/invoices")
        .acting_as(&user)
        .await
        .assert_inertia()
        .equals("monthly_revenue", json!("243.75"));

    Ok(())
}

/// A plan billing 5 seats at $45, so $225 a period.
async fn plan_for(
    client: &Client,
    interval: Interval,
    starts_on: Date,
    ends_on: Option<Date>,
) -> laravel::Result<RecurringInvoice> {
    recurring::start(Plan {
        client_id: client.id,
        interval,
        starts_on,
        ends_on,
        due_days: 30,
        notes: None,
        lines: vec![PlanLine {
            description: "Managed IT".to_owned(),
            quantity: decimal("5"),
            unit_price: decimal("45.00"),
        }],
    })
    .await
}

fn decimal(value: &str) -> Decimal {
    value.parse().expect("a valid decimal")
}
