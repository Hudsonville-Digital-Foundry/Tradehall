import { Head, Link, router, usePage } from '@inertiajs/react';
import {
    ArrowDown,
    ArrowUp,
    ChevronDown,
    ChevronLeft,
    Compass,
    Ellipsis,
    Eye,
    EyeOff,
    Pin,
    PinOff,
    Search,
    SlidersHorizontal,
    X,
} from 'lucide-react';
import { useEffect, useRef, useState, type ReactNode } from 'react';

import AppearanceToggle from '@/components/AppearanceToggle';
import { SidebarLogo } from '@/components/BrandLogo';
import CommandPalette, { openCommandPalette } from '@/components/CommandPalette';
import CustomHtml from '@/components/CustomHtml';
import DemoBanner from '@/components/DemoBanner';
import ImpersonationBanner from '@/components/ImpersonationBanner';
import { ShortcutHelp, ShortcutPending, useKeyboardShortcuts } from '@/components/KeyboardShortcuts';
import Toaster from '@/components/Toaster';
import WelcomeTour from '@/components/WelcomeTour';
import { navIcon } from '@/lib/icons';
import { useLivePulse } from '@/lib/live-highlight';
import { rememberRecent } from '@/lib/recent';
import { bindingLabel, isMacPlatform } from '@/lib/shortcuts';
import { openTour, startTourFor, tourIsPaused, useTour } from '@/lib/tour';
import { saveLayout } from '@/lib/save-layout';
import { useScrollLock } from '@/lib/scroll-lock';
import { cn } from '@/lib/utils';
import type { NavItem, Pin as PinRecord, SharedProps, SidebarLayout } from '@/types';

/** How many entries the phone tab bar shows before "More". */
const TAB_BAR_SLOTS = 4;

export default function AppLayout({ title, children }: { title: string; children: ReactNode }) {
    const page = usePage<SharedProps>();
    const { auth, navigation, name, brand } = page.props;
    const pins = page.props.pins ?? [];
    const quickActions = page.props.quick_actions ?? [];
    const path = page.url.split('?')[0];
    const activeHref = mostSpecificMatch(
        navigation.map((item) => item.href),
        path,
    );
    const active = navigation.find((item) => item.href === activeHref);
    const isStaff = auth.user?.is_staff ?? false;
    const [menuOpen, setMenuOpen] = useState(false);
    const [paletteOpen, setPaletteOpen] = useState(false);
    const [helpOpen, setHelpOpen] = useState(false);
    useScrollLock(menuOpen);
    const [isMac, setIsMac] = useState(false);

    useEffect(() => setIsMac(isMacPlatform()), []);

    // The welcome tour opens on a person's first page after signing in. A demo's accounts are
    // shared, so there each browser keeps its own progress.
    const tour = useTour();
    const tourProgress = page.props.tour ?? null;
    const perBrowser = Boolean(page.props.demo);
    // Staff viewing as a contact don't get, or finish, the contact's tour.
    const viewingAs = Boolean(page.props.impersonation);
    useEffect(() => {
        if (auth.user && !viewingAs) startTourFor(auth.user.id, tourProgress, perBrowser);
        // Only who is signed in matters; later pages carry progress this tab already knows.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [auth.user?.id, perBrowser, viewingAs]);
    const tourHref = tour.open && tour.index > 0 ? tour.steps[tour.index]?.href : undefined;

    const shortcuts = useKeyboardShortcuts({
        navigation,
        quickActions,
        settings: page.props.shortcuts ?? null,
        isStaff,
        openPalette: () => {
            setMenuOpen(false);
            setHelpOpen(false);
            setPaletteOpen((open) => !open);
        },
        openHelp: () => {
            setPaletteOpen(false);
            setHelpOpen(true);
        },
    });
    const paletteBinding = shortcuts.bindings.get('palette') ?? '';

    // Close the phone menu whenever a visit starts, so tapping a link doesn't leave it covering the page.
    useEffect(() => router.on('start', () => setMenuOpen(false)), []);

    useEffect(() => {
        const onKey = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                setMenuOpen(false);
            }
        };
        const onOpen = () => {
            setMenuOpen(false);
            setPaletteOpen(true);
        };
        const onHelp = () => {
            setPaletteOpen(false);
            setHelpOpen(true);
        };
        window.addEventListener('keydown', onKey);
        window.addEventListener('tradehall:command-palette', onOpen);
        window.addEventListener('tradehall:shortcut-help', onHelp);

        return () => {
            window.removeEventListener('keydown', onKey);
            window.removeEventListener('tradehall:command-palette', onOpen);
            window.removeEventListener('tradehall:shortcut-help', onHelp);
        };
    }, []);

    const pinned = pins
        .map((pin) => ({
            pin,
            item: navigation.find((item) => item.href === pin.href),
        }))
        .filter((entry): entry is { pin: PinRecord; item: NavItem } => entry.item !== undefined);
    const pinFor = (href: string) => pins.find((pin) => pin.href === href);
    const [layout, setLayout] = useState<SidebarLayout>(page.props.sidebar_layout ?? emptyLayout);

    // The tab bar leads with home, then the user's pins, then the first other pages, and ends with More.
    const home = navigation[0];
    const tabs = home
        ? [
              home,
              ...pinned.map((entry) => entry.item).filter((item) => item.href !== home.href),
              ...navigation.filter(
                  (item) =>
                      item.href !== home.href &&
                      item.href !== '/settings' &&
                      !pinFor(item.href) &&
                      !layout.hidden.includes(item.href),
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

    // A record under a sidebar page, such as one ticket, goes on the palette's recent list.
    const userId = auth.user?.id;
    const recentSection = backTo && !/\/(create|edit)$/.test(path) ? backTo.label : null;
    useEffect(() => {
        if (userId && recentSection) rememberRecent(userId, { href: path, title, section: recentSection });
    }, [userId, recentSection, path, title]);

    const [wideLogo, setWideLogo] = useState(false);
    const logo = brand && <SidebarLogo brand={brand} onWide={setWideLogo} />;

    const navLink = (item: NavItem, section: string) => (
        <NavLink
            key={`${section}:${item.href}`}
            item={item}
            active={item.href === activeHref}
            pin={pinFor(item.href)}
            pinnable={item.href !== home?.href}
            highlight={item.href === tourHref}
        />
    );

    const [collapsed, toggleGroup] = useCollapsedGroups();
    const [arranging, setArranging] = useState(false);
    const arrangedGroups = arrangeNavigation(groupNavigation(navigation), layout);
    // An entry the person hid still shows while they're on it, so the page never loses its place.
    const groups = arranging
        ? arrangedGroups
        : arrangedGroups
              .map((group) => ({
                  ...group,
                  items: group.items.filter(
                      (item) =>
                          !layout.hidden.includes(item.href) || item.href === activeHref || item.href === tourHref,
                  ),
              }))
              .filter((group) => group.items.length > 0);
    const changeLayout = (next: SidebarLayout) => {
        setLayout(next);
        saveLayout('/sidebar/layout', next);
    };
    const moveGroup = (label: string, by: number) => {
        const labels = arrangedGroups.map((group) => group.label);
        const from = labels.indexOf(label);
        const to = from + by;
        if (to < 0 || to >= labels.length) return;
        [labels[from], labels[to]] = [labels[to], labels[from]];
        changeLayout({ ...layout, groups: labels.filter((label) => label !== '') });
    };
    const moveItem = (item: NavItem, by: number) => {
        const group = arrangedGroups.find((candidate) => candidate.items.includes(item));
        if (!group) return;
        const hrefs = group.items.map((entry) => entry.href);
        const from = hrefs.indexOf(item.href);
        const to = from + by;
        if (to < 0 || to >= hrefs.length) return;
        [hrefs[from], hrefs[to]] = [hrefs[to], hrefs[from]];
        changeLayout({ ...layout, order: [...layout.order.filter((href) => !hrefs.includes(href)), ...hrefs] });
    };
    const toggleHidden = (item: NavItem) =>
        changeLayout({
            ...layout,
            hidden: layout.hidden.includes(item.href)
                ? layout.hidden.filter((href) => href !== item.href)
                : [...layout.hidden, item.href],
        });
    const customized = layout.groups.length > 0 || layout.order.length > 0 || layout.hidden.length > 0;

    const sidebar = (
        <>
            {isStaff && (
                <div className="px-3 pb-3">
                    <button
                        type="button"
                        onClick={openCommandPalette}
                        className="flex w-full items-center gap-2 rounded-md border border-sidebar-border bg-sidebar-accent/40 px-3 py-2 text-sm opacity-80 transition hover:bg-sidebar-accent/70 hover:opacity-100 active:scale-[0.98]"
                    >
                        <Search className="size-4" aria-hidden />
                        <span className="flex-1 text-left">Search</span>
                        {paletteBinding && (
                            <kbd className="hidden rounded border border-current/20 px-1.5 text-[10px] md:inline">
                                {bindingLabel(paletteBinding, isMac)}
                            </kbd>
                        )}
                    </button>
                </div>
            )}
            <nav className="flex-1 space-y-4 overflow-y-auto overscroll-contain px-3 pb-4" aria-label="Main">
                {arranging && (
                    <div className="rounded-md border border-sidebar-border bg-sidebar-accent/40 px-3 py-2 text-xs">
                        <p className="opacity-80">
                            Move headings and pages, or hide pages you don&apos;t use. Search still finds hidden pages.
                        </p>
                        <div className="mt-2 flex gap-2">
                            <button
                                type="button"
                                onClick={() => setArranging(false)}
                                className="rounded bg-sidebar-primary px-2 py-1 font-medium text-sidebar-primary-foreground"
                            >
                                Done
                            </button>
                            {customized && (
                                <button
                                    type="button"
                                    onClick={() => changeLayout(emptyLayout)}
                                    className="rounded px-2 py-1 opacity-80 hover:bg-sidebar-accent hover:opacity-100"
                                >
                                    Reset
                                </button>
                            )}
                        </div>
                    </div>
                )}
                {pinned.length > 0 && !arranging && (
                    <NavSection label="Pinned">{pinned.map(({ item }) => navLink(item, 'pinned'))}</NavSection>
                )}
                {arranging &&
                    groups.map((group, at) => (
                        <div key={group.label || 'top'}>
                            {group.label && (
                                <div className="flex items-center px-3 pb-1 text-[11px] font-medium tracking-wide uppercase">
                                    <span className="flex-1 opacity-55">{group.label}</span>
                                    <ArrangeButtons
                                        label={group.label}
                                        first={at === 0}
                                        last={at === groups.length - 1}
                                        onMove={(by) => moveGroup(group.label, by)}
                                    />
                                </div>
                            )}
                            <div className="space-y-0.5">
                                {group.items.map((item, index) => (
                                    <ArrangeRow
                                        key={item.href}
                                        item={item}
                                        hidden={layout.hidden.includes(item.href)}
                                        hideable={item.href !== home?.href && item.href !== '/settings'}
                                        first={index === 0}
                                        last={index === group.items.length - 1}
                                        onMove={(by) => moveItem(item, by)}
                                        onToggle={() => toggleHidden(item)}
                                    />
                                ))}
                            </div>
                        </div>
                    ))}
                {!arranging &&
                    groups.map((group) => (
                        <NavSection
                            key={group.label || 'top'}
                            label={group.label}
                            collapsed={
                                collapsed.includes(group.label) &&
                                !group.items.some((item) => item.href === activeHref || item.href === tourHref)
                            }
                            onToggle={() => toggleGroup(group.label)}
                            badge={group.items.reduce((sum, item) => sum + (item.badge ?? 0), 0)}
                        >
                            {group.items.map((item) => navLink(item, group.label))}
                        </NavSection>
                    ))}
            </nav>
            {auth.user && (
                <div className="border-t border-sidebar-border px-5 py-4 text-sm">
                    <div className="font-medium">{auth.user.name}</div>
                    <div className="truncate text-xs opacity-70">{auth.user.email}</div>
                    <button
                        type="button"
                        onClick={() => {
                            setMenuOpen(false);
                            void openTour();
                        }}
                        className="mt-3 -ml-1 flex items-center gap-2 rounded px-1 py-1 text-xs opacity-70 hover:opacity-100"
                    >
                        <Compass className="size-3.5" aria-hidden />
                        {tourIsPaused() ? 'Resume the tour' : 'Take the tour'}
                    </button>
                    {!arranging && (
                        <button
                            type="button"
                            onClick={() => setArranging(true)}
                            className="-ml-1 flex items-center gap-2 rounded px-1 py-1 text-xs opacity-70 hover:opacity-100"
                        >
                            <SlidersHorizontal className="size-3.5" aria-hidden />
                            {layout.hidden.length > 0
                                ? `Arrange the sidebar (${layout.hidden.length} hidden)`
                                : 'Arrange the sidebar'}
                        </button>
                    )}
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
        <>
            <ImpersonationBanner />
            <div className="min-h-screen bg-background text-foreground md:flex">
                <Head title={title} />

                <header className="sticky top-0 z-30 flex items-center justify-between gap-3 border-b border-sidebar-border bg-sidebar px-4 pt-[env(safe-area-inset-top)] text-sidebar-foreground md:hidden">
                    <Link
                        href={home?.href ?? '/'}
                        className="flex min-w-0 items-center gap-2 py-3 text-base font-semibold"
                    >
                        {logo}
                        <span className={wideLogo ? 'sr-only' : 'truncate'}>{name}</span>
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
                    <div
                        className="fixed inset-0 z-40 overscroll-contain md:hidden"
                        role="dialog"
                        aria-modal="true"
                        aria-label="Menu"
                    >
                        <button
                            type="button"
                            className="absolute inset-0 animate-fade-in bg-black/50"
                            aria-label="Close menu"
                            onClick={() => setMenuOpen(false)}
                        />
                        <aside
                            id="mobile-menu"
                            className="absolute inset-y-0 left-0 flex animate-slide-in-left w-72 max-w-[85%] flex-col bg-sidebar pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] text-sidebar-foreground shadow-xl"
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
                        <span className={wideLogo ? 'sr-only' : 'min-w-0 truncate'}>{name}</span>
                    </div>
                    {sidebar}
                </aside>

                <main className="flex min-w-0 flex-1 flex-col px-4 pt-6 pb-[calc(5rem+env(safe-area-inset-bottom))] md:px-8 md:py-8">
                    <DemoBanner className="mb-6" />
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
                    <div key={page.component} className="flex-1 animate-page-in">
                        {children}
                    </div>
                    <CustomHtml slot="portal_footer" className="mt-10" />
                    {/* Room for the welcome tour's card, so the bottom of the page can scroll above it. */}
                    <div aria-hidden className="shrink-0" style={{ height: 'var(--tour-inset, 0px)' }} />
                </main>

                {tabs.length > 0 && (
                    <nav
                        aria-label="Quick"
                        className="fixed inset-x-0 bottom-0 z-30 grid border-t border-sidebar-border bg-sidebar pb-[env(safe-area-inset-bottom)] text-sidebar-foreground md:hidden"
                        style={{
                            gridTemplateColumns: `repeat(${tabs.length + 1}, minmax(0, 1fr))`,
                        }}
                    >
                        {tabs.map((item) => (
                            <TabLink
                                key={item.href}
                                item={item}
                                active={item.href === activeHref}
                                highlight={item.href === tourHref}
                            />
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
                    quickActions={quickActions}
                    bindings={shortcuts.bindings}
                    userId={userId ?? null}
                    searchRecords={isStaff}
                />
                <ShortcutHelp
                    open={helpOpen}
                    onClose={() => setHelpOpen(false)}
                    actions={shortcuts.actions}
                    bindings={shortcuts.bindings}
                    disabled={page.props.shortcuts?.disabled ?? false}
                />
                <ShortcutPending step={shortcuts.waitingFor} />
                <WelcomeTour path={path} hasTabBar={tabs.length > 0} />
                <Toaster />
            </div>
        </>
    );
}

function NavSection({
    label,
    children,
    collapsed = false,
    onToggle,
    badge = 0,
}: {
    label: string;
    children: ReactNode;
    collapsed?: boolean;
    onToggle?: () => void;
    /** The group's badges added up, shown while it's collapsed. */
    badge?: number;
}) {
    const pulse = useLivePulse(badge);

    return (
        <div>
            {label &&
                (onToggle ? (
                    <button
                        type="button"
                        onClick={onToggle}
                        aria-expanded={!collapsed}
                        className="group flex w-full items-center gap-1 rounded px-3 pb-1 text-[11px] font-medium tracking-wide uppercase opacity-55 hover:opacity-90"
                    >
                        {label}
                        <ChevronDown
                            className={cn('size-3 transition-transform', collapsed && '-rotate-90')}
                            aria-hidden
                        />
                        {collapsed && badge > 0 && (
                            <span
                                key={pulse}
                                className="ml-auto animate-pop-in rounded-full bg-primary px-1.5 text-[10px] text-primary-foreground tabular-nums"
                            >
                                {badge}
                            </span>
                        )}
                    </button>
                ) : (
                    <div className="px-3 pb-1 text-[11px] font-medium tracking-wide uppercase opacity-55">{label}</div>
                ))}
            {!collapsed && <div className="space-y-0.5">{children}</div>}
        </div>
    );
}

const collapsedKey = 'sidebar.collapsed';

/** The sidebar headings the person folded away, kept in this browser. */
function useCollapsedGroups(): [string[], (label: string) => void] {
    const [collapsed, setCollapsed] = useState<string[]>(() => {
        if (typeof window === 'undefined') return [];
        try {
            const saved = JSON.parse(window.localStorage.getItem(collapsedKey) ?? '[]');
            return Array.isArray(saved) ? saved.filter((label) => typeof label === 'string') : [];
        } catch {
            return [];
        }
    });
    const toggle = (label: string) =>
        setCollapsed((current) => {
            const next = current.includes(label) ? current.filter((l) => l !== label) : [...current, label];
            try {
                window.localStorage.setItem(collapsedKey, JSON.stringify(next));
            } catch {
                // Private browsing can refuse storage; the fold then lasts until the next page.
            }
            return next;
        });

    return [collapsed, toggle];
}

function NavLink({
    item,
    active,
    pin,
    pinnable,
    highlight = false,
}: {
    item: NavItem;
    active: boolean;
    pin: PinRecord | undefined;
    pinnable: boolean;
    /** The welcome tour is showing this page. */
    highlight?: boolean;
}) {
    const Icon = navIcon(item.icon);
    const pulse = useLivePulse(item.badge ?? 0);
    const row = useRef<HTMLDivElement>(null);
    // Bring the page the tour is showing into view in a long sidebar.
    useEffect(() => {
        if (highlight) row.current?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    }, [highlight]);
    // The sidebar changes at once; the server's answer replaces the guess when it arrives.
    const togglePin = () =>
        pin
            ? router.delete(`/pins/${pin.id}`, {
                  preserveScroll: true,
                  preserveState: true,
                  optimistic: (props) => ({
                      pins: (props.pins as PinRecord[]).filter((existing) => existing.id !== pin.id),
                  }),
              })
            : router.post(
                  '/pins',
                  { href: item.href },
                  {
                      preserveScroll: true,
                      preserveState: true,
                      optimistic: (props) => ({
                          pins: [...(props.pins as PinRecord[]), { id: -Date.now(), href: item.href }],
                      }),
                  },
              );

    return (
        <div
            ref={row}
            className={cn(
                'group flex items-center rounded-md transition-colors',
                active
                    ? 'bg-sidebar-accent font-medium text-sidebar-accent-foreground'
                    : 'hover:bg-sidebar-accent/60 hover:text-sidebar-accent-foreground',
                highlight && 'ring-2 ring-sidebar-primary',
            )}
        >
            <Link
                href={item.href}
                aria-current={active ? 'page' : undefined}
                className="flex min-w-0 flex-1 items-center gap-3 px-3 py-2.5 text-sm transition-transform active:scale-[0.98] md:py-2"
            >
                <Icon className="size-4 shrink-0 opacity-80 transition-opacity group-hover:opacity-100" aria-hidden />
                <span className="truncate">{item.label}</span>
                {item.badge ? (
                    <span
                        key={pulse}
                        className="ml-auto min-w-5 animate-pop-in rounded-full bg-primary px-1.5 text-center text-xs leading-5 font-medium text-primary-foreground"
                    >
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
    return <span className="absolute -top-0.5 -right-1 size-2 animate-pop-in rounded-full bg-primary" aria-hidden />;
}

function TabLink({ item, active, highlight = false }: { item: NavItem; active: boolean; highlight?: boolean }) {
    const Icon = navIcon(item.icon);
    const pulse = useLivePulse(item.badge ?? 0);

    return (
        <Link
            href={item.href}
            aria-current={active ? 'page' : undefined}
            className={cn(
                'flex min-w-0 flex-col items-center gap-0.5 px-1 pt-2 pb-1.5 text-[11px]',
                active ? 'text-sidebar-primary' : 'opacity-75',
                highlight && 'rounded-md opacity-100 ring-2 ring-sidebar-primary ring-inset',
            )}
        >
            <span className="relative">
                <Icon className="size-5" aria-hidden />
                {item.badge ? <UnreadDot key={pulse} /> : null}
            </span>
            <span className="max-w-full truncate">
                {item.label}
                {item.badge ? <span className="sr-only">, {item.badge} unread</span> : null}
            </span>
        </Link>
    );
}

const emptyLayout: SidebarLayout = { groups: [], order: [], hidden: [] };

/** Puts headings and their pages in the person's order; anything they never moved follows in the server's order. */
function arrangeNavigation(
    groups: { label: string; items: NavItem[] }[],
    layout: SidebarLayout,
): { label: string; items: NavItem[] }[] {
    const rank = (list: string[], key: string, fallback: number) => {
        const at = list.indexOf(key);
        return at === -1 ? list.length + fallback : at;
    };
    // The untitled top group (home and the like) always leads.
    const [top, rest] = groups[0]?.label === '' ? [groups.slice(0, 1), groups.slice(1)] : [[], groups];

    return [
        ...top,
        ...rest
            .map((group, at) => ({ group, at: rank(layout.groups, group.label, at) }))
            .sort((a, b) => a.at - b.at)
            .map(({ group }) => group),
    ].map((group) => ({
        ...group,
        items: group.items
            .map((item, at) => ({ item, at: rank(layout.order, item.href, at) }))
            .sort((a, b) => a.at - b.at)
            .map(({ item }) => item),
    }));
}

function ArrangeButtons({
    label,
    first,
    last,
    onMove,
}: {
    label: string;
    first: boolean;
    last: boolean;
    onMove: (by: number) => void;
}) {
    const style = 'rounded p-1.5 opacity-60 hover:bg-sidebar-accent hover:opacity-100 disabled:opacity-20 md:p-1';

    return (
        <>
            <button
                type="button"
                className={style}
                disabled={first}
                onClick={() => onMove(-1)}
                aria-label={`Move ${label} up`}
            >
                <ArrowUp className="size-3.5" aria-hidden />
            </button>
            <button
                type="button"
                className={style}
                disabled={last}
                onClick={() => onMove(1)}
                aria-label={`Move ${label} down`}
            >
                <ArrowDown className="size-3.5" aria-hidden />
            </button>
        </>
    );
}

function ArrangeRow({
    item,
    hidden,
    hideable,
    first,
    last,
    onMove,
    onToggle,
}: {
    item: NavItem;
    hidden: boolean;
    hideable: boolean;
    first: boolean;
    last: boolean;
    onMove: (by: number) => void;
    onToggle: () => void;
}) {
    const Icon = navIcon(item.icon);

    return (
        <div className="flex items-center rounded-md pl-3 text-sm">
            <Icon className={cn('size-4 shrink-0', hidden ? 'opacity-30' : 'opacity-80')} aria-hidden />
            <span className={cn('ml-3 flex-1 truncate py-1.5', hidden && 'line-through opacity-45')}>{item.label}</span>
            <ArrangeButtons label={item.label} first={first} last={last} onMove={onMove} />
            {hideable && (
                <button
                    type="button"
                    onClick={onToggle}
                    aria-pressed={hidden}
                    aria-label={hidden ? `Show ${item.label}` : `Hide ${item.label}`}
                    title={hidden ? `Show ${item.label}` : `Hide ${item.label}`}
                    className="mr-1 rounded p-1.5 opacity-60 hover:bg-sidebar-accent hover:opacity-100 md:p-1"
                >
                    {hidden ? <EyeOff className="size-3.5" aria-hidden /> : <Eye className="size-3.5" aria-hidden />}
                </button>
            )}
        </div>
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
