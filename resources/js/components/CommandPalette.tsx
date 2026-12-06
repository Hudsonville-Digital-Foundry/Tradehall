import { router } from '@inertiajs/react';
import { CornerDownLeft, Search } from 'lucide-react';
import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react';

import { navIcon } from '@/lib/icons';
import { cn } from '@/lib/utils';
import type { NavItem, SearchResult } from '@/types';

interface Entry {
    key: string;
    section: string;
    title: string;
    detail?: string;
    href: string;
    icon?: string;
}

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
    searchRecords,
}: {
    open: boolean;
    onClose: () => void;
    navigation: NavItem[];
    searchRecords: boolean;
}) {
    const [query, setQuery] = useState('');
    const [records, setRecords] = useState<SearchResult[]>([]);
    const [loading, setLoading] = useState(false);
    const [active, setActive] = useState(0);
    const input = useRef<HTMLInputElement>(null);
    const list = useRef<HTMLUListElement>(null);

    useEffect(() => {
        if (!open) return;
        setQuery('');
        setRecords([]);
        setActive(0);
        requestAnimationFrame(() => input.current?.focus());
    }, [open]);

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
        const pages: Entry[] = navigation
            .filter((item) => term === '' || item.label.toLowerCase().includes(term))
            .map((item) => ({
                key: `page:${item.href}`,
                section: 'Pages',
                title: item.label,
                detail: item.group || undefined,
                href: item.href,
                icon: item.icon,
            }));
        const found: Entry[] = records.map((result) => ({
            key: `record:${result.href}`,
            section: result.kind,
            title: result.title,
            detail: result.detail || undefined,
            href: result.href,
        }));

        return [...pages, ...found];
    }, [navigation, query, records]);

    useEffect(() => setActive((index) => Math.min(index, Math.max(entries.length - 1, 0))), [entries.length]);

    useEffect(() => {
        list.current?.querySelector<HTMLElement>(`[data-index="${active}"]`)?.scrollIntoView({ block: 'nearest' });
    }, [active]);

    if (!open) return null;

    const go = (entry: Entry | undefined) => {
        if (!entry) return;
        onClose();
        router.visit(entry.href);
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
                className="absolute inset-0 bg-black/50"
                aria-label="Close search"
                onClick={onClose}
            />
            <div
                role="dialog"
                aria-modal="true"
                aria-label="Search"
                className="relative flex max-h-[80vh] w-full max-w-xl flex-col overflow-hidden rounded-xl border bg-popover text-popover-foreground shadow-2xl"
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
                        const Icon = entry.icon ? navIcon(entry.icon) : null;
                        const startsSection = index === 0 || entries[index - 1].section !== entry.section;

                        return (
                            <li key={entry.key} role="presentation">
                                {startsSection && (
                                    <div className="px-2 pt-2 pb-1 text-xs font-medium text-muted-foreground">
                                        {entry.section === 'Pages' ? 'Pages' : `${entry.section}s`}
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
                                        'flex w-full items-center gap-3 rounded-md px-2 py-2.5 text-left text-sm md:py-2',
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
                                    {index === active && (
                                        <CornerDownLeft
                                            className="hidden size-3.5 text-muted-foreground md:block"
                                            aria-hidden
                                        />
                                    )}
                                </button>
                            </li>
                        );
                    })}
                    {entries.length === 0 && (
                        <li className="px-2 py-6 text-center text-sm text-muted-foreground">
                            {loading ? 'Searching…' : 'Nothing matches that.'}
                        </li>
                    )}
                    {entries.length > 0 && loading && (
                        <li className="px-2 py-2 text-xs text-muted-foreground">Searching records…</li>
                    )}
                </ul>
            </div>
        </div>
    );
}
