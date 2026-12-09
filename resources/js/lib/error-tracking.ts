// Reports browser errors to the same Sentry-compatible tracker as the server, when the owner set
// SENTRY_DSN. app.html writes the meta tags only then, so installs without it load nothing extra.
function meta(name: string): string | undefined {
    return document.querySelector<HTMLMetaElement>(`meta[name="${name}"]`)?.content || undefined;
}

export function startErrorTracking(): void {
    if (typeof document === 'undefined') {
        return;
    }

    const dsn = meta('sentry-dsn');
    if (!dsn) {
        return;
    }

    void import('@sentry/browser').then((Sentry) => {
        Sentry.init({
            dsn,
            environment: meta('sentry-environment'),
            release: meta('sentry-release'),
        });
    });
}
