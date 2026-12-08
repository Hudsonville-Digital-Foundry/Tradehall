import { router } from '@inertiajs/react';
import { Clock, Compass, CornerDownLeft, Keyboard, Plus, Search, SunMoon } from 'lucide-react';
import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';

import { ShortcutKeys } from '@/components/KeyboardShortcuts';
import { Skeleton } from '@/components/ui';
import { toggleAppearance } from '@/lib/appearance';
import { navIcon } from '@/lib/icons';
import { recentItems, type RecentItem } from '@/lib/recent';
import { openShortcutHelp } from '@/lib/shortcuts';
import { openTour, tourIsPaused } from '@/lib/tour';
import { cn } from '@/lib/utils';
import type { NavItem, QuickAction, SearchResult } from '@/types';

interface Entry {
    key: string;
    /** The heading the entry sits under; record kinds are made plural. */
    section: string;
    title: string;
    detail?: string;
    href?: string;
    run?: () => void;
    icon?: string | typeof Clock;
    /** The shortcut that does the same thing, shown at the right. */
    binding?: string;
}

const SECTION_LABELS: Record<string, string> = { Recent: 'Recent', Actions: 'Actions', Pages: 'Pages' };

/** Ask the layout to open the command palette, from a button anywhere on the page. */
export function openCommandPalette() {
    window.dispatchEvent(new Event('tradehall:command-palette'));
}

/**
 * Jump to any page in the sidebar, or, for staff, find a client, ticket, invoice, or any record a
 * module offers to search. Opens with Ctrl+K or ⌘K.
 */
export default function CommandPalette({
    open,
    onClose,
    navigation,
    quickActions = [],
    bindings,
    userId = null,
    searchRecords,
}: {
    open: boolean;
    onClose: () => void;
    navigation: NavItem[];
    quickActions?: QuickAction[];
    bindings?: Map<string, string>;
    userId?: number | null;
    searchRecords: boolean;
}) {
    const [query, setQuery] = useState('');
    const [records, setRecords] = useState<SearchResult[]>([]);
    const [loading, setLoading] = useState(false);
    const [active, setActive] = useState(0);
    const [recent, setRecent] = useState<RecentItem[]>([]);
    const input = useRef<HTMLInputElement>(null);
    const list = useRef<HTMLUListElement>(null);

    useEffect(() => {
        if (!open) return;
        setQuery('');
        setRecords([]);
        setActive(0);
        setRecent(userId ? recentItems(userId) : []);
        requestAnimationFrame(() => input.current?.focus());
    }, [open, userId]);

    useEffect(() => {
        const term = query.trim();
        if (!open || !searchRecords || term === '') {
            setRecords([]);
            setLoading(false);
            return;
        }

        const controller = new AbortController();
        setLoading(true);
        const timer = window.setTimeout(() => {
            fetch(`/search?q=${encodeURIComponent(term)}`, {
                headers: { Accept: 'application/json' },
                signal: controller.signal,
            })
                .then((response) => (response.ok ? response.json() : { results: [] }))
                .then((body: { results: SearchResult[] }) => {
                    setRecords(body.results ?? []);
                    setLoading(false);
                })
                .catch(() => undefined);
        }, 150);

        return () => {
            controller.abort();
            window.clearTimeout(timer);
        };
    }, [open, query, searchRecords]);

    const entries = useMemo(() => {
        const term = query.trim().toLowerCase();
        const matches = (...texts: (string | undefined)[]) =>
            term === '' || texts.some((text) => text?.toLowerCase().includes(term));

        const recents: Entry[] = recent
            .filter((item) => matches(item.title, item.section))
            .slice(0, term === '' ? 5 : 3)
            .map((item) => ({
                key: `recent:${item.href}`,
                section: 'Recent',
                title: item.title,
                detail: item.section,
                href: item.href,
                icon: Clock,
            }));
        const actions: Entry[] = [
            ...quickActions.map((action) => ({
                key: `action:${action.key}`,
                section: 'Actions',
                title: action.label,
                href: action.href,
                icon: Plus,
                binding: bindings?.get(`new:${action.key}`),
            })),
            {
                key: 'action:appearance',
                section: 'Actions',
                title: 'Switch light and dark',
                run: toggleAppearance,
                icon: SunMoon,
                binding: bindings?.get('appearance'),
            },
            {
                key: 'action:shortcuts',
                section: 'Actions',
                title: 'Keyboard shortcuts',
                run: openShortcutHelp,
                icon: Keyboard,
                binding: bindings?.get('help'),
            },
            {
                key: 'action:tour',
                section: 'Actions',
                title: tourIsPaused() ? 'Resume the tour' : 'Take the tour',
                detail: 'Welcome tour',
                run: () => void openTour(),
                icon: Compass,
                binding: bindings?.get('tour'),
            },
        ].filter((entry) => matches(entry.title));
        const pages: Entry[] = navigation
            .filter((item) => matches(item.label))
            .map((item) => ({
                key: `page:${item.href}`,
                section: 'Pages',
                title: item.label,
                detail: item.group || undefined,
                href: item.href,
                icon: item.icon,
                binding: bindings?.get(`go:${item.href}`),
            }));
        const found: Entry[] = records.map((result) => ({
            key: `record:${result.href}`,
            section: result.kind,
            title: result.title,
            detail: result.detail || undefined,
            href: result.href,
        }));

        // With nothing typed, recent records and actions lead; once typing, pages match best.
        return term === '' ? [...recents, ...actions, ...pages] : [...pages, ...actions, ...recents, ...found];
    }, [navigation, quickActions, bindings, recent, query, records]);

    useEffect(() => setActive((index) => Math.min(index, Math.max(entries.length - 1, 0))), [entries.length]);

    useEffect(() => {
        list.current?.querySelector<HTMLElement>(`[data-index="${active}"]`)?.scrollIntoView({ block: 'nearest' });
    }, [active]);

    if (!open) return null;

    const go = (entry: Entry | undefined) => {
        if (!entry) return;
        onClose();
        if (entry.run) {
            entry.run();
        } else if (entry.href) {
            router.visit(entry.href);
        }
    };

    const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
        if (event.key === 'ArrowDown') {
            event.preventDefault();
            setActive((index) => (entries.length === 0 ? 0 : (index + 1) % entries.length));
        } else if (event.key === 'ArrowUp') {
            event.preventDefault();
            setActive((index) => (entries.length === 0 ? 0 : (index - 1 + entries.length) % entries.length));
        } else if (event.key === 'Enter') {
            event.preventDefault();
            go(entries[active]);
        } else if (event.key === 'Escape') {
            event.preventDefault();
            onClose();
        }
    };

    return (
        <div className="fixed inset-0 z-50 flex items-start justify-center p-3 pt-[max(0.75rem,env(safe-area-inset-top))] md:p-4 md:pt-[12vh]">
            <button
                type="button"
                className="absolute inset-0 animate-fade-in bg-black/50"
                aria-label="Close search"
                onClick={onClose}
            />
            <div
                role="dialog"
                aria-modal="true"
                aria-label="Search"
                className="relative flex max-h-[80vh] w-full max-w-xl animate-pop-in flex-col overflow-hidden rounded-xl border bg-popover text-popover-foreground shadow-2xl"
            >
                <div className="flex items-center gap-3 border-b px-4">
                    <Search className="size-4 shrink-0 text-muted-foreground" aria-hidden />
                    <input
                        ref={input}
                        value={query}
                        onChange={(event) => {
                            setQuery(event.target.value);
                            setActive(0);
                        }}
                        onKeyDown={onKeyDown}
                        placeholder={searchRecords ? 'Search pages, clients, tickets, invoices…' : 'Go to a page…'}
                        className="h-12 w-full bg-transparent text-base outline-none placeholder:text-muted-foreground md:text-sm"
                        role="combobox"
                        aria-expanded="true"
                        aria-controls="command-palette-results"
                        aria-activedescendant={entries[active] ? `command-palette-${active}` : undefined}
                        autoComplete="off"
                        spellCheck={false}
                    />
                    <kbd className="hidden rounded border px-1.5 py-0.5 text-[10px] text-muted-foreground md:inline">
                        Esc
                    </kbd>
                </div>
                <ul ref={list} id="command-palette-results" role="listbox" className="overflow-y-auto p-2">
                    {entries.map((entry, index) => {
                        const Icon = typeof entry.icon === 'string' ? navIcon(entry.icon) : (entry.icon ?? null);
                        const startsSection = index === 0 || entries[index - 1].section !== entry.section;

                        return (
                            <li key={entry.key} role="presentation">
                                {startsSection && (
                                    <div className="px-2 pt-2 pb-1 text-xs font-medium text-muted-foreground">
                                        {SECTION_LABELS[entry.section] ?? `${entry.section}s`}
                                    </div>
                                )}
                                <button
                                    type="button"
                                    id={`command-palette-${index}`}
                                    role="option"
                                    aria-selected={index === active}
                                    data-index={index}
                                    onMouseMove={() => setActive(index)}
                                    onClick={() => go(entry)}
                                    className={cn(
                                        'flex w-full items-center gap-3 rounded-md px-2 py-2.5 text-left text-sm transition-colors duration-75 md:py-2',
                                        index === active && 'bg-accent text-accent-foreground',
                                    )}
                                >
                                    {Icon && <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden />}
                                    <span className="min-w-0 flex-1 truncate">
                                        {entry.title}
                                        {entry.detail && (
                                            <span className="ml-2 text-xs text-muted-foreground">{entry.detail}</span>
                                        )}
                                    </span>
                                    {entry.binding && (
                                        <ShortcutKeys
                                            binding={entry.binding}
                                            className="hidden shrink-0 md:inline-flex"
                                        />
                                    )}
                                    {index === active && !entry.binding && (
                                        <CornerDownLeft
                                            className="hidden size-3.5 text-muted-foreground md:block"
                                            aria-hidden
                                        />
                                    )}
                                </button>
                            </li>
                        );
                    })}
                    {entries.length === 0 && !loading && (
                        <li className="px-2 py-6 text-center text-sm text-muted-foreground">Nothing matches that.</li>
                    )}
                    {loading && (
                        <li className="space-y-2 px-2 py-2" aria-label="Searching records">
                            {[0, 1, 2].map((row) => (
                                <div key={row} className="flex items-center gap-3">
                                    <Skeleton className="size-4" />
                                    <Skeleton className={cn('h-3.5', ['w-2/5', 'w-3/5', 'w-1/3'][row])} />
                                </div>
                            ))}
                        </li>
                    )}
                </ul>
            </div>
        </div>
    );
}
