import { Link } from '@inertiajs/react';

import { cn } from '@/lib/utils';
import { groupTabs, useClientTabs } from '@/layouts/ClientLayout';

/**
 * The top of a client's Overview: a card per tab group with each tab's one-line summary, so the
 * state of the client reads at a glance and every line opens its tab. Empty optional tabs stay out.
 */
export default function AtAGlance() {
    const tabs = useClientTabs().filter((tab) => tab.summary && !(tab.optional && tab.summary.count === 0));
    const groups = groupTabs(tabs);
    if (groups.length === 0) return null;

    return (
        <section aria-label="At a glance" className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            {groups.map((group) => (
                <div key={group.href} className="rounded-lg border bg-card p-4">
                    <h2 className="mb-2 text-xs font-medium tracking-wide text-muted-foreground uppercase">
                        {group.group ?? group.label}
                    </h2>
                    <ul className="space-y-1.5">
                        {group.tabs.map((tab) => (
                            <li key={tab.href}>
                                <Link
                                    href={tab.href}
                                    className="group flex items-baseline justify-between gap-3 text-sm"
                                >
                                    <span className="font-medium text-foreground group-hover:text-primary">
                                        {tab.label}
                                    </span>
                                    <span
                                        className={cn(
                                            'text-right',
                                            tab.summary?.attention
                                                ? 'font-medium text-primary'
                                                : 'text-muted-foreground',
                                        )}
                                    >
                                        {tab.summary?.detail}
                                    </span>
                                </Link>
                            </li>
                        ))}
                    </ul>
                </div>
            ))}
        </section>
    );
}
