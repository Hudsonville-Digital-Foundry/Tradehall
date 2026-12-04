mod inspire;
pub mod schema;

use laravel::schedule::{self, Schedule};

#[schedule::tasks]
fn schedule(schedule: &mut Schedule) {
    schedule.command("inspire").hourly();
    schedule.command("updates:check").hourly().without_overlapping();
}
