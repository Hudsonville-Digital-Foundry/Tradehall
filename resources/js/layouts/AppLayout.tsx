import { Head, Link, router, usePage } from '@inertiajs/react';
import { useEffect, useState, type ReactNode } from 'react';

import { brandStyle } from '@/lib/brand';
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

    // Close the phone menu whenever a visit starts, so tapping a link doesn't leave it covering the page.
    useEffect(() => router.on('start', () => setMenuOpen(false)), []);

    useEffect(() => {
        if (!menuOpen) return;

        const close = (event: KeyboardEvent) => event.key === 'Escape' && setMenuOpen(false);
        window.addEventListener('keydown', close);

        return () => window.removeEventListener('keydown', close);
    }, [menuOpen]);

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
                            className={`block rounded-md px-3 py-2.5 text-sm md:py-2 ${active ? 'bg-stone-700 text-white' : 'hover:bg-stone-800'}`}
                        >
                            {item.label}
                        </Link>
                    );
                })}
            </nav>
            {auth.user && (
                <div className="border-t border-stone-800 px-5 py-4 text-sm">
                    <div className="font-medium text-white">{auth.user.name}</div>
                    <div className="truncate text-xs text-stone-400">{auth.user.email}</div>
                    <button
                        className="mt-2 py-1 text-xs text-stone-400 hover:text-white"
                        onClick={() => router.post('/logout')}
                    >
                        Log out
                    </button>
                </div>
            )}
        </>
    );

    return (
        <div className="min-h-screen bg-stone-50 text-stone-900 md:flex">
            <Head title={title} />
            <style>{brandStyle(brand?.color)}</style>

            <header className="sticky top-0 z-30 flex items-center justify-between bg-stone-900 px-4 py-3 text-white md:hidden">
                <Link href={navigation[0]?.href ?? '/'} className="text-base font-semibold">
                    {name}
                </Link>
                <button
                    type="button"
                    onClick={() => setMenuOpen(true)}
                    className="-mr-2 rounded-md p-2 hover:bg-stone-800"
                    aria-label="Open menu"
                    aria-expanded={menuOpen}
                    aria-controls="mobile-menu"
                >
                    <MenuIcon />
                </button>
            </header>

            {menuOpen && (
                <div className="fixed inset-0 z-40 md:hidden" role="dialog" aria-modal="true" aria-label="Menu">
                    <button
                        type="button"
                        className="absolute inset-0 bg-stone-950/50"
                        aria-label="Close menu"
                        onClick={() => setMenuOpen(false)}
                    />
                    <aside
                        id="mobile-menu"
                        className="absolute inset-y-0 left-0 flex w-72 max-w-[85%] flex-col bg-stone-900 text-stone-200 shadow-xl"
                    >
                        <div className="flex items-center justify-between px-5 py-4">
                            <span className="text-lg font-semibold text-white">{name}</span>
                            <button
                                type="button"
                                onClick={() => setMenuOpen(false)}
                                className="-mr-2 rounded-md p-2 hover:bg-stone-800"
                                aria-label="Close menu"
                            >
                                <CloseIcon />
                            </button>
                        </div>
                        {sidebar}
                    </aside>
                </div>
            )}

            <aside className="sticky top-0 hidden h-screen w-56 shrink-0 flex-col bg-stone-900 text-stone-200 md:flex">
                <div className="flex items-center gap-3 px-5 py-5 text-lg font-semibold text-white">
                    {brand?.logo_url && (
                        <img
                            src={brand.logo_url}
                            alt=""
                            className="h-8 w-auto max-w-16 rounded bg-white object-contain p-0.5"
                        />
                    )}
                    <span className="min-w-0 truncate">{name}</span>
                </div>
                {sidebar}
            </aside>

            <main className="min-w-0 flex-1 px-4 py-6 md:px-8 md:py-8">
                {typeof toast === 'string' && (
                    <div className="mb-6 rounded-md border border-green-200 bg-green-50 px-4 py-3 text-sm text-green-800">
                        {toast}
                    </div>
                )}
                {children}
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
