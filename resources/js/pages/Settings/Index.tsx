import { Link, usePage } from '@inertiajs/react';

import { PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { SettingsSection, SharedProps } from '@/types';

const groups: { key: SettingsSection['group']; label: string }[] = [
    { key: 'account', label: 'Your account' },
    { key: 'business', label: 'Business' },
];

export default function SettingsIndex() {
    const sections = usePage<SharedProps>().props.settings_sections ?? [];

    return (
        <AppLayout title="Settings">
            <PageHeader title="Settings" />
            <div className="space-y-8">
                {groups.map((group) => {
                    const items = sections.filter((section) => section.group === group.key);

                    if (items.length === 0) {
                        return null;
                    }

                    return (
                        <section key={group.key}>
                            <h2 className="mb-2 text-xs font-semibold tracking-wide text-muted-foreground uppercase">
                                {group.label}
                            </h2>
                            <ul className="divide-y divide-border overflow-hidden rounded-lg border border-border bg-card sm:grid sm:grid-cols-2 sm:gap-px sm:divide-y-0 sm:bg-border">
                                {items.map((section) => (
                                    <li key={section.href} className="bg-card">
                                        <Link
                                            href={section.href}
                                            className="flex items-center justify-between gap-4 px-4 py-4 hover:bg-accent"
                                        >
                                            <span>
                                                <span className="block text-sm font-medium text-foreground">
                                                    {section.label}
                                                </span>
                                                <span className="mt-0.5 block text-sm text-muted-foreground">
                                                    {section.description}
                                                </span>
                                            </span>
                                            <span aria-hidden className="text-muted-foreground">
                                                ›
                                            </span>
                                        </Link>
                                    </li>
                                ))}
                            </ul>
                        </section>
                    );
                })}
            </div>
        </AppLayout>
    );
}
