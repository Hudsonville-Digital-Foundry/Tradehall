const queues = new Map<string, Promise<unknown>>();

/**
 * Saves a person's layout with PUT, one request at a time per address, so quick changes land in
 * the order they were made and the last one wins.
 */
export function saveLayout(url: string, layout: unknown): void {
    const previous = queues.get(url) ?? Promise.resolve();
    const next = previous
        .then(() =>
            fetch(url, {
                method: 'PUT',
                headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
                body: JSON.stringify(layout),
            }),
        )
        .catch(() => undefined);
    queues.set(url, next);
}
