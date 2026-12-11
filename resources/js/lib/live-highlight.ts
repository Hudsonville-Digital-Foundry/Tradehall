import { useEffect, useMemo, useRef } from 'react';

// Only changes that arrive by live update are highlighted, so changing a list's filter or page
// doesn't flash every row. A live prop reloads within a few seconds of its event.
const highlightFor = 10_000;
let liveAt = 0;

if (typeof document !== 'undefined') {
    document.addEventListener('inertia:live', () => {
        liveAt = Date.now();
    });
}

const arrivedLive = () => Date.now() - liveAt < highlightFor;

/**
 * Returns the class that briefly highlights an item a live update added or changed, so someone
 * looking at the page notices it. Items are matched by key and compared by version, which by
 * default is the whole item.
 */
export function useLiveHighlight<T>(
    items: readonly T[],
    keyOf: (item: T) => string | number,
    versionOf: (item: T) => unknown = (item) => JSON.stringify(item),
): (item: T) => string {
    const previous = useRef<Map<string | number, unknown> | null>(null);

    const fresh = useMemo(() => {
        const changed = new Set<string | number>();
        const before = previous.current;
        if (before && arrivedLive()) {
            for (const item of items) {
                const key = keyOf(item);
                if (!before.has(key) || before.get(key) !== versionOf(item)) changed.add(key);
            }
        }

        return changed;
    }, [items]);

    useEffect(() => {
        previous.current = new Map(items.map((item) => [keyOf(item), versionOf(item)]));
    }, [items]);

    return (item) => (fresh.has(keyOf(item)) ? 'animate-live' : '');
}

/**
 * Returns a key that changes when a count goes up by live update, so a badge keyed on it mounts
 * again and plays its entrance animation.
 */
export function useLivePulse(count: number): string {
    const previous = useRef(count);
    const pulses = useRef(0);
    if (count > previous.current && arrivedLive()) pulses.current += 1;
    previous.current = count;

    return `pulse-${pulses.current}`;
}
