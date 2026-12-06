import { Head, Link, router, usePage } from '@inertiajs/react';
import { ChevronLeft, Ellipsis, Pin, PinOff, Search, X } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';

import AppearanceToggle from '@/components/AppearanceToggle';
import CommandPalette, { openCommandPalette } from '@/components/CommandPalette';
import CustomHtml from '@/components/CustomHtml';
import { navIcon } from '@/lib/icons';
import { cn } from '@/lib/utils';
import type { NavItem, Pin as PinRecord, SharedProps } from '@/types';

/** How many entries the phone tab bar shows before "More". */
const TAB_BAR_SLOTS = 4;

export default function AppLayout({ title, children }: { title: string; children: ReactNode }) {
    const page = usePage<SharedProps>();
    const { auth, navigation, name, brand } = page.props;
    const pins = page.props.pins ?? [];
    const toast = page.flash?.toast;
    const path = page.url.split('?')[0];
    const activeHref = mostSpecificMatch(
        navigation.map((item) => item.href),
        path,
    );
    const active = navigation.find((item) => item.href === activeHref);
    const isStaff = auth.user?.is_staff ?? false;
    const [menuOpen, setMenuOpen] = useState(false);
    const [paletteOpen, setPaletteOpen] = useState(false);
    const [shortcut, setShortcut] = useState('Ctrl K');

    useEffect(() => setShortcut(/Mac|iPhone|iPad/.test(navigator.platform) ? '⌘K' : 'Ctrl K'), []);

    // Close the phone menu whenever a visit starts, so tapping a link doesn't leave it covering the page.
    useEffect(() => router.on('start', () => setMenuOpen(false)), []);

    useEffect(() => {
        const onKey = (event: KeyboardEvent) => {
            if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
                event.preventDefault();
                setMenuOpen(false);
                setPaletteOpen((open) => !open);
            } else if (event.key === 'Escape') {
                setMenuOpen(false);
            }
        };
        const onOpen = () => {
            setMenuOpen(false);
            setPaletteOpen(true);
        };
        window.addEventListener('keydown', onKey);
        window.addEventListener('tradehall:command-palette', onOpen);

        return () => {
            window.removeEventListener('keydown', onKey);
            window.removeEventListener('tradehall:command-palette', onOpen);
        };
    }, []);

    const pinned = pins
        .map((pin) => ({ pin, item: navigation.find((item) => item.href === pin.href) }))
        .filter((entry): entry is { pin: PinRecord; item: NavItem } => entry.item !== undefined);
    const pinFor = (href: string) => pins.find((pin) => pin.href === href);

    // The tab bar leads with home, then the user's pins, then the first other pages, and ends with More.
    const home = navigation[0];
    const tabs = home
        ? [
              home,
              ...pinned.map((entry) => entry.item).filter((item) => item.href !== home.href),
              ...navigation.filter(
                  (item) => item.href !== home.href && item.href !== '/settings' && !pinFor(item.href),
              ),
          ].slice(0, TAB_BAR_SLOTS)
        : [];
    const unreadElsewhere = navigation.some(
        (item) => (item.badge ?? 0) > 0 && !tabs.some((tab) => tab.href === item.href),
    );
    const moreActive = activeHref !== undefined && !tabs.some((item) => item.href === activeHref);

    // A page below a sidebar entry, such as one ticket, links back to the entry. Settings pages draw
    // their own way back.
    const backTo =
        active && active.href !== path && active.href !== home?.href && !path.startsWith('/settings') ? active : null;

    const logo = brand?.logo_url && (
        <img src={brand.logo_url} alt="" className="h-8 w-auto max-w-16 rounded bg-white object-contain p-0.5" />
    );

    const navLink = (item: NavItem, section: string) => (
        <NavLink
            key={`${section}:${item.href}`}
            item={item}
            active={item.href === activeHref}
            pin={pinFor(item.href)}
            pinnable={item.href !== home?.href}
        />
    );

    const groups = groupNavigation(navigation);

    const sidebar = (
        <>
            {isStaff && (
                <div className="px-3 pb-3">
                    <button
                        type="button"
                        onClick={openCommandPalette}
                        className="flex w-full items-center gap-2 rounded-md border border-sidebar-border bg-sidebar-accent/40 px-3 py-2 text-sm opacity-80 transition hover:opacity-100"
                    >
                        <Search className="size-4" aria-hidden />
                        <span className="flex-1 text-left">Search</span>
                        <kbd className="hidden rounded border border-current/20 px-1.5 text-[10px] md:inline">
                            {shortcut}
                        </kbd>
                    </button>
                </div>
            )}
            <nav className="flex-1 space-y-4 overflow-y-auto px-3 pb-4" aria-label="Main">
                {pinned.length > 0 && (
                    <NavSection label="Pinned">{pinned.map(({ item }) => navLink(item, 'pinned'))}</NavSection>
                )}
                {groups.map((group) => (
                    <NavSection key={group.label || 'top'} label={group.label}>
                        {group.items.map((item) => navLink(item, group.label))}
                    </NavSection>
                ))}
            </nav>
            {auth.user && (
                <div className="border-t border-sidebar-border px-5 py-4 text-sm">
                    <div className="font-medium">{auth.user.name}</div>
                    <div className="truncate text-xs opacity-70">{auth.user.email}</div>
                    <div className="mt-3 flex items-center justify-between gap-2">
                        <button
                            className="py-1 text-xs opacity-70 hover:opacity-100"
                            onClick={() => router.post('/logout')}
                        >
                            Log out
                        </button>
                        <AppearanceToggle />
                    </div>
                </div>
            )}
        </>
    );

    return (
        <div className="min-h-screen bg-background text-foreground md:flex">
            <Head title={title} />

            <header className="sticky top-0 z-30 flex items-center justify-between gap-3 border-b border-sidebar-border bg-sidebar px-4 pt-[env(safe-area-inset-top)] text-sidebar-foreground md:hidden">
                <Link href={home?.href ?? '/'} className="flex min-w-0 items-center gap-2 py-3 text-base font-semibold">
                    {logo}
                    <span className="truncate">{name}</span>
                </Link>
                {isStaff && (
                    <button
                        type="button"
                        onClick={openCommandPalette}
                        className="-mr-2 rounded-md p-2 hover:bg-sidebar-accent"
                        aria-label="Search"
                    >
                        <Search className="size-5" aria-hidden />
                    </button>
                )}
            </header>

            {menuOpen && (
                <div className="fixed inset-0 z-40 md:hidden" role="dialog" aria-modal="true" aria-label="Menu">
                    <button
                        type="button"
                        className="absolute inset-0 bg-black/50"
                        aria-label="Close menu"
                        onClick={() => setMenuOpen(false)}
                    />
                    <aside
                        id="mobile-menu"
                        className="absolute inset-y-0 left-0 flex w-72 max-w-[85%] flex-col bg-sidebar pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] text-sidebar-foreground shadow-xl"
                    >
                        <div className="flex items-center justify-between px-5 py-4">
                            <span className="truncate text-lg font-semibold">{name}</span>
                            <button
                                type="button"
                                onClick={() => setMenuOpen(false)}
                                className="-mr-2 rounded-md p-2 hover:bg-sidebar-accent"
                                aria-label="Close menu"
                            >
                                <X className="size-6" aria-hidden />
                            </button>
                        </div>
                        {sidebar}
                    </aside>
                </div>
            )}

            <aside className="sticky top-0 hidden h-screen w-60 shrink-0 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground md:flex">
                <div className="flex items-center gap-3 px-5 py-5 text-lg font-semibold">
                    {logo}
                    <span className="min-w-0 truncate">{name}</span>
                </div>
                {sidebar}
            </aside>

            <main className="flex min-w-0 flex-1 flex-col px-4 pt-6 pb-[calc(5rem+env(safe-area-inset-bottom))] md:px-8 md:py-8">
                <CustomHtml slot="portal_header" className="mb-6" />
                {backTo && (
                    <Link
                        href={backTo.href}
                        className="mb-3 -ml-1 inline-flex w-fit items-center gap-1 rounded-md px-1 py-1 text-sm text-muted-foreground hover:text-foreground"
                    >
                        <ChevronLeft className="size-4" aria-hidden />
                        {backTo.label}
                    </Link>
                )}
                {typeof toast === 'string' && (
                    <div
                        role="status"
                        className="mb-6 rounded-md border border-success/30 bg-success/10 px-4 py-3 text-sm text-success"
                    >
                        {toast}
                    </div>
                )}
                <div className="flex-1">{children}</div>
                <CustomHtml slot="portal_footer" className="mt-10" />
            </main>

            {tabs.length > 0 && (
                <nav
                    aria-label="Quick"
                    className="fixed inset-x-0 bottom-0 z-30 grid border-t border-sidebar-border bg-sidebar pb-[env(safe-area-inset-bottom)] text-sidebar-foreground md:hidden"
                    style={{ gridTemplateColumns: `repeat(${tabs.length + 1}, minmax(0, 1fr))` }}
                >
                    {tabs.map((item) => (
                        <TabLink key={item.href} item={item} active={item.href === activeHref} />
                    ))}
                    <button
                        type="button"
                        onClick={() => setMenuOpen(true)}
                        aria-expanded={menuOpen}
                        aria-controls="mobile-menu"
                        className={cn(
                            'flex flex-col items-center gap-0.5 px-1 pt-2 pb-1.5 text-[11px]',
                            moreActive ? 'text-sidebar-primary' : 'opacity-75',
                        )}
                    >
                        <span className="relative">
                            <Ellipsis className="size-5" aria-hidden />
                            {unreadElsewhere && <UnreadDot />}
                        </span>
                        More
                        {unreadElsewhere && <span className="sr-only">, unread messages</span>}
                    </button>
                </nav>
            )}

            <CommandPalette
                open={paletteOpen}
                onClose={() => setPaletteOpen(false)}
                navigation={navigation}
                searchRecords={isStaff}
            />
        </div>
    );
}

function NavSection({ label, children }: { label: string; children: ReactNode }) {
    return (
        <div>
            {label && (
                <div className="px-3 pb-1 text-[11px] font-medium tracking-wide uppercase opacity-55">{label}</div>
            )}
            <div className="space-y-0.5">{children}</div>
        </div>
    );
}

function NavLink({
    item,
    active,
    pin,
    pinnable,
}: {
    item: NavItem;
    active: boolean;
    pin: PinRecord | undefined;
    pinnable: boolean;
}) {
    const Icon = navIcon(item.icon);
    const togglePin = () =>
        pin
            ? router.delete(`/pins/${pin.id}`, { preserveScroll: true, preserveState: true })
            : router.post('/pins', { href: item.href }, { preserveScroll: true, preserveState: true });

    return (
        <div
            className={cn(
                'group flex items-center rounded-md transition-colors',
                active
                    ? 'bg-sidebar-accent font-medium text-sidebar-accent-foreground'
                    : 'hover:bg-sidebar-accent/60 hover:text-sidebar-accent-foreground',
            )}
        >
            <Link
                href={item.href}
                aria-current={active ? 'page' : undefined}
                className="flex min-w-0 flex-1 items-center gap-3 px-3 py-2.5 text-sm md:py-2"
            >
                <Icon className="size-4 shrink-0 opacity-80" aria-hidden />
                <span className="truncate">{item.label}</span>
                {item.badge ? (
                    <span className="ml-auto min-w-5 rounded-full bg-primary px-1.5 text-center text-xs leading-5 font-medium text-primary-foreground">
                        {item.badge}
                        <span className="sr-only"> unread</span>
                    </span>
                ) : null}
            </Link>
            {pinnable && (
                <button
                    type="button"
                    onClick={togglePin}
                    title={pin ? `Unpin ${item.label}` : `Pin ${item.label}`}
                    aria-label={pin ? `Unpin ${item.label}` : `Pin ${item.label}`}
                    aria-pressed={pin !== undefined}
                    className={cn(
                        'mr-1 rounded p-2 transition hover:bg-sidebar-accent focus-visible:opacity-100 md:p-1.5',
                        pin ? 'opacity-60' : 'opacity-40',
                        '[@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover:opacity-70',
                    )}
                >
                    {pin ? <PinOff className="size-3.5" aria-hidden /> : <Pin className="size-3.5" aria-hidden />}
                </button>
            )}
        </div>
    );
}

function UnreadDot() {
    return <span className="absolute -top-0.5 -right-1 size-2 rounded-full bg-primary" aria-hidden />;
}

function TabLink({ item, active }: { item: NavItem; active: boolean }) {
    const Icon = navIcon(item.icon);

    return (
        <Link
            href={item.href}
            aria-current={active ? 'page' : undefined}
            className={cn(
                'flex min-w-0 flex-col items-center gap-0.5 px-1 pt-2 pb-1.5 text-[11px]',
                active ? 'text-sidebar-primary' : 'opacity-75',
            )}
        >
            <span className="relative">
                <Icon className="size-5" aria-hidden />
                {item.badge ? <UnreadDot /> : null}
            </span>
            <span className="max-w-full truncate">
                {item.label}
                {item.badge ? <span className="sr-only">, {item.badge} unread</span> : null}
            </span>
        </Link>
    );
}

/** Splits the sidebar into its headed groups, keeping the order the server sent. */
function groupNavigation(items: NavItem[]): { label: string; items: NavItem[] }[] {
    const groups: { label: string; items: NavItem[] }[] = [];
    for (const item of items) {
        const label = item.group ?? '';
        const last = groups[groups.length - 1];
        if (last && last.label === label) {
            last.items.push(item);
        } else {
            groups.push({ label, items: [item] });
        }
    }

    return groups;
}

function mostSpecificMatch(hrefs: string[], path: string): string | undefined {
    return hrefs
        .filter((href) => path === href || path.startsWith(href === '/' ? '/' : `${href}/`))
        .sort((a, b) => b.length - a.length)[0];
}
