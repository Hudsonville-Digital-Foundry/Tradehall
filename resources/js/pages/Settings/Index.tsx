import { Link, usePage } from '@inertiajs/react';
import { useState } from 'react';

import { SettingsSearchInput, SettingsSearchResults } from '@/components/SettingsSearch';
import { PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { settingsGroups } from '@/lib/settings';
import type { SharedProps } from '@/types';

export default function SettingsIndex() {
    const sections = usePage<SharedProps>().props.settings_sections ?? [];
    const [query, setQuery] = useState('');

    return (
        <AppLayout title="Settings">
            <PageHeader title="Settings" />
            <SettingsSearchInput value={query} onChange={setQuery} className="mb-8 max-w-md" />
            {query.trim() !== '' ? (
                <SettingsSearchResults sections={sections} query={query} />
            ) : (
                <div className="space-y-8">
                    {settingsGroups(sections).map((group) => (
                        <section key={group.key}>
                            <h2 className="mb-2 flex items-center gap-2 text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                                <group.icon aria-hidden className="size-3.5" />
                                {group.label}
                            </h2>
                            <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
                                {group.pages.map(({ page, tabs }) => (
                                    <li
                                        key={page.href}
                                        className="rounded-lg border border-border bg-card shadow-xs transition-colors hover:bg-accent"
                                    >
                                        <Link href={page.href} className="block px-4 pt-4 pb-2">
                                            <span className="block text-sm font-medium text-foreground">
                                                {page.label}
                                            </span>
                                            <span className="mt-0.5 block text-sm text-muted-foreground">
                                                {page.description}
                                            </span>
                                        </Link>
                                        {tabs.length > 0 ? (
                                            <p className="flex flex-wrap gap-x-3 gap-y-1 px-4 pb-4 text-xs">
                                                {tabs.map((tab) => (
                                                    <Link
                                                        key={tab.href}
                                                        href={tab.href}
                                                        className="text-primary hover:underline"
                                                    >
                                                        {tab.label}
                                                    </Link>
                                                ))}
                                            </p>
                                        ) : (
                                            <div className="pb-2" />
                                        )}
                                    </li>
                                ))}
                            </ul>
                        </section>
                    ))}
                </div>
            )}
        </AppLayout>
    );
}
