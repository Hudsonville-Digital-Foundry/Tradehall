import type { LiveChannel, LiveEventHandler, LiveTransport } from '@inertiajs/core';

type Broadcast = { channel: string; event: string };

/**
 * The Inertia live transport for Tradehall's own broadcasts. Props that follow an event with Live
 * or LiveOn on the server subscribe here, and one server-sent event stream per tab (GET /live)
 * carries every channel the page follows, so no WebSocket server is needed.
 *
 * The server ends each stream after a few minutes and the page opens a fresh one from the last
 * broadcast it saw, so nothing is missed. A hidden tab closes its stream, so a forgotten tab
 * doesn't keep a server that sleeps when idle (such as a demo) awake, and Inertia reloads every
 * live prop once the tab is shown and the stream is back.
 */
export function sseLive(): LiveTransport {
    const subscribers = new Map<string, Set<{ event: string; handler: LiveEventHandler }>>();
    const statusListeners = new Set<(connected: boolean) => void>();
    let stream: EventSource | null = null;
    let streaming = '';
    let lastId = '';
    let pending: ReturnType<typeof setTimeout> | undefined;

    const report = (connected: boolean) => statusListeners.forEach((listener) => listener(connected));

    const close = () => {
        stream?.close();
        stream = null;
        streaming = '';
    };

    const open = () => {
        const channels = [...subscribers.keys()].sort();
        const wanted = channels.join(' ');
        if (wanted === streaming && stream) return;
        close();
        if (channels.length === 0 || document.hidden || typeof EventSource === 'undefined') return;

        const query = new URLSearchParams();
        channels.forEach((channel) => query.append('channel', channel));
        if (lastId) query.set('after', lastId);

        const source = new EventSource(`/live?${query}`);
        stream = source;
        streaming = wanted;
        source.addEventListener('open', () => report(true));
        source.addEventListener('error', () => {
            report(false);
            // The browser retries a dropped stream by itself, but gives up on a refused one.
            if (source.readyState === EventSource.CLOSED && stream === source) {
                close();
                pending = setTimeout(open, 30000);
            }
        });
        source.addEventListener('live', (message) => {
            const event = message as MessageEvent<string>;
            lastId = event.lastEventId || lastId;
            const broadcast = JSON.parse(event.data) as Broadcast;
            subscribers.get(broadcast.channel)?.forEach((subscriber) => {
                if (subscriber.event === broadcast.event) subscriber.handler({});
            });
        });
        source.addEventListener('update', (message) => {
            if ((message as MessageEvent<string>).data !== '</stream>') return;
            close();
            pending = setTimeout(open, 250);
        });
    };

    // Subscriptions change together when a page swaps, so they reopen the stream once.
    const reopen = () => {
        clearTimeout(pending);
        pending = setTimeout(open, 50);
    };

    if (typeof document !== 'undefined') {
        document.addEventListener('visibilitychange', () => {
            if (document.hidden) {
                clearTimeout(pending);
                close();
                report(false);
            } else {
                open();
            }
        });
    }

    return {
        subscribe(channel: LiveChannel, event: string, handler: LiveEventHandler) {
            const name = channel.type === 'public' ? channel.name : `${channel.type}-${channel.name}`;
            const subscriber = { event, handler };
            const set = subscribers.get(name) ?? new Set();
            set.add(subscriber);
            subscribers.set(name, set);
            reopen();

            return () => {
                set.delete(subscriber);
                if (set.size === 0) subscribers.delete(name);
                reopen();
            };
        },
        onStatusChange(callback) {
            statusListeners.add(callback);

            return () => statusListeners.delete(callback);
        },
    };
}
