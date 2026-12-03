use laravel::config::Section;

/// Proxies whose `X-Forwarded-*` headers are trusted, as comma-separated addresses or networks
/// such as `10.0.0.0/8`. Behind a TLS-terminating proxy, generated URLs (OAuth metadata, Stripe
/// redirects) need the forwarded scheme and host.
#[derive(Debug, Clone, Section)]
pub struct Proxies {
    #[env("TRUSTED_PROXIES", default = "")]
    pub trusted: String,
}
