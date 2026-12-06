import { Link, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { SettingsSection, SharedProps } from '@/types';

const groups: { key: SettingsSection['group']; label: string }[] = [
    { key: 'account', label: 'Your account' },
    { key: 'business', label: 'Business' },
];

/**
 * Wraps a settings page. Wide screens show the settings menu beside the page; phones show a
 * link back to the menu instead, since the menu is its own page there.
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

    return (
        <AppLayout title={title}>
            <Link
                href="/settings"
                className="mb-4 inline-block text-sm text-muted-foreground hover:text-foreground md:hidden"
            >
                ‹ Settings
            </Link>
            <div className="md:flex md:gap-8">
                <nav aria-label="Settings" className="hidden w-52 shrink-0 md:block">
                    {groups.map((group) => {
                        const items = sections.filter((section) => section.group === group.key);

                        if (items.length === 0) {
                            return null;
                        }

                        return (
                            <div key={group.key} className="mb-6">
                                <h2 className="mb-2 px-3 text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                                    {group.label}
                                </h2>
                                {items.map((section) => {
                                    const active = path === section.href || path.startsWith(`${section.href}/`);

                                    return (
                                        <Link
                                            key={section.href}
                                            href={section.href}
                                            aria-current={active ? 'page' : undefined}
                                            className={`block rounded-md px-3 py-2 text-sm ${active ? 'bg-card font-medium text-foreground shadow-xs ring-1 ring-border' : 'text-muted-foreground hover:bg-accent'}`}
                                        >
                                            {section.label}
                                        </Link>
                                    );
                                })}
                            </div>
                        );
                    })}
                </nav>
                <div className="min-w-0 flex-1">
                    <PageHeader title={title} description={description} actions={actions} />
                    {children}
                </div>
            </div>
        </AppLayout>
    );
}
