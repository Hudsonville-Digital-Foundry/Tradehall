import { Head, Link, router, usePage } from '@inertiajs/react';
import { useEffect, useState, type ReactNode } from 'react';

import AppearanceToggle from '@/components/AppearanceToggle';
import CustomHtml from '@/components/CustomHtml';
import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

export default function AppLayout({ title, children }: { title: string; children: ReactNode }) {
    const page = usePage<SharedProps>();
    const { auth, navigation, name, brand } = page.props;
    const toast = page.flash?.toast;
    const activeHref = mostSpecificMatch(
        navigation.map((item) => item.href),
        page.url.split('?')[0],
    );
    const [menuOpen, setMenuOpen] = useState(false);
    const unread = navigation.some((item) => (item.badge ?? 0) > 0);

    // Close the phone menu whenever a visit starts, so tapping a link doesn't leave it covering the page.
    useEffect(() => router.on('start', () => setMenuOpen(false)), []);

    useEffect(() => {
        if (!menuOpen) return;

        const close = (event: KeyboardEvent) => event.key === 'Escape' && setMenuOpen(false);
        window.addEventListener('keydown', close);

        return () => window.removeEventListener('keydown', close);
    }, [menuOpen]);

    const logo = brand?.logo_url && (
        <img src={brand.logo_url} alt="" className="h-8 w-auto max-w-16 rounded bg-white object-contain p-0.5" />
    );

    const sidebar = (
        <>
            <nav className="flex-1 space-y-1 overflow-y-auto px-3" aria-label="Main">
                {navigation.map((item) => {
                    const active = item.href === activeHref;

                    return (
                        <Link
                            key={item.href}
                            href={item.href}
                            aria-current={active ? 'page' : undefined}
                            className={cn(
                                'flex items-center justify-between gap-2 rounded-md px-3 py-2.5 text-sm transition-colors md:py-2',
                                active
                                    ? 'bg-sidebar-accent font-medium text-sidebar-accent-foreground'
                                    : 'hover:bg-sidebar-accent/60 hover:text-sidebar-accent-foreground',
                            )}
                        >
                            {item.label}
                            {item.badge ? (
                                <span className="min-w-5 rounded-full bg-primary px-1.5 text-center text-xs leading-5 font-medium text-primary-foreground">
                                    {item.badge}
                                    <span className="sr-only"> unread</span>
                                </span>
                            ) : null}
                        </Link>
                    );
                })}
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

            <header className="sticky top-0 z-30 flex items-center justify-between border-b border-sidebar-border bg-sidebar px-4 py-3 text-sidebar-foreground md:hidden">
                <Link
                    href={navigation[0]?.href ?? '/'}
                    className="flex min-w-0 items-center gap-2 text-base font-semibold"
                >
                    {logo}
                    <span className="truncate">{name}</span>
                </Link>
                <button
                    type="button"
                    onClick={() => setMenuOpen(true)}
                    className="relative -mr-2 rounded-md p-2 hover:bg-sidebar-accent"
                    aria-label={unread ? 'Open menu, unread messages' : 'Open menu'}
                    aria-expanded={menuOpen}
                    aria-controls="mobile-menu"
                >
                    <MenuIcon />
                    {unread && (
                        <span className="absolute top-1.5 right-1.5 size-2 rounded-full bg-primary" aria-hidden />
                    )}
                </button>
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
                        className="absolute inset-y-0 left-0 flex w-72 max-w-[85%] flex-col bg-sidebar text-sidebar-foreground shadow-xl"
                    >
                        <div className="flex items-center justify-between px-5 py-4">
                            <span className="text-lg font-semibold">{name}</span>
                            <button
                                type="button"
                                onClick={() => setMenuOpen(false)}
                                className="-mr-2 rounded-md p-2 hover:bg-sidebar-accent"
                                aria-label="Close menu"
                            >
                                <CloseIcon />
                            </button>
                        </div>
                        {sidebar}
                    </aside>
                </div>
            )}

            <aside className="sticky top-0 hidden h-screen w-56 shrink-0 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground md:flex">
                <div className="flex items-center gap-3 px-5 py-5 text-lg font-semibold">
                    {logo}
                    <span className="min-w-0 truncate">{name}</span>
                </div>
                {sidebar}
            </aside>

            <main className="flex min-w-0 flex-1 flex-col px-4 py-6 md:px-8 md:py-8">
                <CustomHtml slot="portal_header" className="mb-6" />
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
        </div>
    );
}

function MenuIcon() {
    return (
        <svg viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth={2} aria-hidden>
            <path strokeLinecap="round" d="M4 7h16M4 12h16M4 17h16" />
        </svg>
    );
}

function CloseIcon() {
    return (
        <svg viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth={2} aria-hidden>
            <path strokeLinecap="round" d="M6 6l12 12M18 6L6 18" />
        </svg>
    );
}

function mostSpecificMatch(hrefs: string[], path: string): string | undefined {
    return hrefs
        .filter((href) => path === href || path.startsWith(href === '/' ? '/' : `${href}/`))
        .sort((a, b) => b.length - a.length)[0];
}
