import { Head, Link, router, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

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

    return (
        <div className="flex min-h-screen bg-stone-50 text-stone-900">
            <Head title={title} />
            <style>{brandStyle(brand?.color)}</style>
            <aside className="flex w-56 shrink-0 flex-col bg-stone-900 text-stone-200">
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
                <nav className="flex-1 space-y-1 px-3">
                    {navigation.map((item) => {
                        const active = item.href === activeHref;

                        return (
                            <Link
                                key={item.href}
                                href={item.href}
                                className={`block rounded-md px-3 py-2 text-sm ${active ? 'bg-stone-700 text-white' : 'hover:bg-stone-800'}`}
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
                            className="mt-2 text-xs text-stone-400 hover:text-white"
                            onClick={() => router.post('/logout')}
                        >
                            Log out
                        </button>
                    </div>
                )}
            </aside>
            <main className="flex-1 px-8 py-8">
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

function mostSpecificMatch(hrefs: string[], path: string): string | undefined {
    return hrefs
        .filter((href) => path === href || path.startsWith(href === '/' ? '/' : `${href}/`))
        .sort((a, b) => b.length - a.length)[0];
}
