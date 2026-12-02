//! The modules this build of Tradehall ships with.
//!
//! To add a module, add its crate to `Cargo.toml` and list its provider here. Each one brings its
//! own routes, migrations, permissions, and pages.

use laravel::foundation::Providers;

pub fn install(providers: &mut Providers) {
    tradehall_core::install!(
        providers,
        [
            tradehall_agents::Agents,
            tradehall_invoicing::Invoicing,
            tradehall_mcp::Mcp,
            tradehall_projects::Projects,
            tradehall_stripe::Stripe,
            tradehall_support::Support,
            tradehall_timesheets::Timesheets,
        ]
    );
}
