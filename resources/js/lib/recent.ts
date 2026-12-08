export interface RecentItem {
    href: string;
    title: string;
    /** The sidebar page it sits under, such as Tickets. */
    section: string;
}

const LIMIT = 8;

function storageKey(userId: number) {
    return `tradehall:recent:${userId}`;
}

/** The records the user opened lately on this device, newest first. */
export function recentItems(userId: number): RecentItem[] {
    try {
        const items = JSON.parse(localStorage.getItem(storageKey(userId)) ?? '[]');

        return Array.isArray(items) ? items.filter((item) => item && typeof item.href === 'string') : [];
    } catch {
        return [];
    }
}

export function rememberRecent(userId: number, item: RecentItem) {
    if (!item.title) return;

    try {
        const items = [item, ...recentItems(userId).filter((existing) => existing.href !== item.href)].slice(0, LIMIT);
        localStorage.setItem(storageKey(userId), JSON.stringify(items));
    } catch {
        // Private browsing can refuse storage; recent items are a convenience.
    }
}
