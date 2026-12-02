//! Stripe: clients pay invoices on Stripe's hosted Checkout page, keep cards on file, manage them
//! in Stripe's hosted customer portal, and can turn on autopay so new invoices charge their saved
//! card. No card data touches Tradehall.

pub mod api;
pub mod handlers;
pub mod listeners;
pub mod models;
pub mod payments;
pub mod webhook;

use laravel::auth::Authenticate;
use laravel::config::{Config, Env, Section};
use laravel::container::Registrar;
use laravel::foundation::ServiceProvider;
use laravel::http::middleware::PreventRequestForgery;
use tradehall_core::{InvoiceAction, Manifest, Module, NavItem};

use crate::handlers::{autopay, billing, card_management, checkouts, webhooks};

pub struct Stripe;

#[derive(Debug, Clone, Section)]
pub struct StripeConfig {
    /// The secret API key. Empty turns online payment off.
    #[env("STRIPE_SECRET", default = "")]
    pub secret_key: String,
    /// The signing secret of the webhook endpoint pointed at `/stripe/webhook`.
    #[env("STRIPE_WEBHOOK_SECRET", default = "")]
    pub webhook_secret: String,
    #[env("STRIPE_CURRENCY", default = "usd")]
    pub currency: String,
}

impl Module for Stripe {
    fn manifest(&self) -> Manifest {
        Manifest {
            id: "stripe",
            name: "Stripe",
            version: env!("CARGO_PKG_VERSION"),
            description: "Online card payments, saved cards, and autopay through Stripe's hosted pages.",
        }
    }

    fn portal_navigation(&self) -> Vec<NavItem> {
        if !configured() {
            return Vec::new();
        }

        vec![NavItem {
            label: "Billing",
            href: "/portal/billing",
            permission: None,
        }]
    }

    fn invoice_actions(&self) -> Vec<InvoiceAction> {
        if !configured() {
            return Vec::new();
        }

        vec![InvoiceAction {
            label: "Pay online",
            path: "/portal/invoices/{invoice}/checkout",
        }]
    }
}

/// Whether a secret key is set. Without one the module hides its buttons and pages.
pub fn configured() -> bool {
    !laravel::config().section::<StripeConfig>().secret_key.is_empty()
}

impl ServiceProvider for Stripe {
    fn config(&self, config: &mut Config, env: &Env) {
        config.discover(env!("CARGO_CRATE_NAME"), env);
    }

    fn register(&self, app: &mut Registrar) {
        app.migrations().add(laravel::db::migrations!("database/migrations"));
        app.discover(env!("CARGO_CRATE_NAME"));

        app.routing().web(|route| {
            route
                .post("/stripe/webhook", webhooks::store)
                .without_middleware::<PreventRequestForgery>();

            route.middleware(Authenticate).group(|route| {
                route.post("/portal/invoices/{invoice}/checkout", checkouts::store);
                route.get("/portal/invoices/{invoice}/checkout", checkouts::show);
                route.get("/portal/billing", billing::show);
                route.post("/portal/billing/cards", card_management::store);
                route.put("/portal/billing/autopay", autopay::update);
            });
        });
    }
}
