// Tradehall's service worker. It shows the notifications Tradehall pushes and opens the page one
// is about when it's tapped. It caches nothing: every page still comes from the server.

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));

self.addEventListener('push', (event) => {
    let message = {};
    try {
        message = event.data ? event.data.json() : {};
    } catch {
        message = { body: event.data ? event.data.text() : '' };
    }

    const url =
        typeof message.url === 'string' && message.url.startsWith('/') && !message.url.startsWith('//')
            ? message.url
            : '/';

    // Safari ends a subscription whose push shows nothing, so every push shows a notification.
    event.waitUntil(
        Promise.all([
            self.registration.showNotification(message.title || 'Tradehall', {
                body: message.body || '',
                icon: '/icon-192.png',
                badge: '/icon-192.png',
                tag: message.tag || undefined,
                renotify: Boolean(message.tag),
                data: { url },
            }),
            self.navigator.setAppBadge ? self.navigator.setAppBadge().catch(() => {}) : Promise.resolve(),
        ]),
    );
});

self.addEventListener('notificationclick', (event) => {
    event.notification.close();
    const target = new URL(event.notification.data?.url || '/', self.location.origin).href;

    event.waitUntil(
        (async () => {
            if (self.navigator.clearAppBadge) {
                await self.navigator.clearAppBadge().catch(() => {});
            }
            const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
            for (const client of windows) {
                if (new URL(client.url).origin === self.location.origin && 'focus' in client) {
                    await client.focus();
                    if ('navigate' in client) {
                        return client.navigate(target).catch(() => self.clients.openWindow(target));
                    }
                    return undefined;
                }
            }
            return self.clients.openWindow(target);
        })(),
    );
});
