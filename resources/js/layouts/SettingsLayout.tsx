import { Link, usePage } from '@inertiajs/react';
import { useState, type ReactNode } from 'react';

import { SettingsSearchInput, SettingsSearchResults } from '@/components/SettingsSearch';
import { PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { currentSection, settingsGroups, tabsFor } from '@/lib/settings';
import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

/**
 * Wraps a settings page. Wide screens show the grouped settings menu, with a search box, beside
 * the page; phones show a link back to the menu instead, since the menu is its own page there.
 * A page with tabs, such as Branding with Theme and Custom code, gets them across the top.
 */
export default function SettingsLayout({
    title,
    description,
    actions,
    children,
}: {
    title: string;
    description?: ReactNode;
    actions?: ReactNode;
    children: ReactNode;
}) {
    const page = usePage<SharedProps>();
    const sections = page.props.settings_sections ?? [];
    const path = page.url.split('?')[0];
    const current = currentSection(sections, path);
    const activeHref = current?.parent ?? current?.href;
    const tabs = tabsFor(sections, path);
    const [query, setQuery] = useState('');

    return (
        <AppLayout title={title}>
            <Link
                href="/settings"
                className="mb-4 inline-block text-sm text-muted-foreground hover:text-foreground md:hidden"
            >
                ‹ Settings
            </Link>
            <div className="md:flex md:gap-8">
                <nav
                    aria-label="Settings"
                    className="hidden w-56 shrink-0 md:sticky md:top-4 md:block md:max-h-[calc(100vh-2rem)] md:self-start md:overflow-y-auto md:pb-4"
                >
                    <SettingsSearchInput value={query} onChange={setQuery} className="mb-4" />
                    {query.trim() !== '' ? (
                        <SettingsSearchResults sections={sections} query={query} compact />
                    ) : (
                        settingsGroups(sections).map((group) => (
                            <div key={group.key} className="mb-5">
                                <h2 className="mb-1 flex items-center gap-2 px-3 text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                                    <group.icon aria-hidden className="size-3.5" />
                                    {group.label}
                                </h2>
                                {group.pages.map(({ page: section }) => {
                                    const active = section.href === activeHref;

                                    return (
                                        <Link
                                            key={section.href}
                                            href={section.href}
                                            aria-current={active ? 'page' : undefined}
                                            className={cn(
                                                'block rounded-md px-3 py-1.5 text-sm',
                                                active
                                                    ? 'bg-card font-medium text-foreground shadow-xs ring-1 ring-border'
                                                    : 'text-muted-foreground hover:bg-accent hover:text-foreground',
                                            )}
                                        >
                                            {section.label}
                                        </Link>
                                    );
                                })}
                            </div>
                        ))
                    )}
                </nav>
                <div className="min-w-0 flex-1">
                    <PageHeader title={title} description={description} actions={actions} />
                    {tabs.length > 0 && (
                        <nav
                            aria-label={`${tabs[0].label} pages`}
                            className="-mx-4 mb-6 flex gap-1 overflow-x-auto border-b px-4 md:mx-0 md:px-0"
                        >
                            {tabs.map((tab) => {
                                const active = tab.href === current?.href;

                                return (
                                    <Link
                                        key={tab.href}
                                        href={tab.href}
                                        aria-current={active ? 'page' : undefined}
                                        className={cn(
                                            '-mb-px shrink-0 border-b-2 px-3 py-2 text-sm whitespace-nowrap',
                                            active
                                                ? 'border-primary font-medium text-foreground'
                                                : 'border-transparent text-muted-foreground hover:text-foreground',
                                        )}
                                    >
                                        {tab.tab ?? tab.label}
                                    </Link>
                                );
                            })}
                        </nav>
                    )}
                    {children}
                </div>
            </div>
        </AppLayout>
    );
}
