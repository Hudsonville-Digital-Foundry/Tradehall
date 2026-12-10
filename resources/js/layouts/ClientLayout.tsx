import { usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { Archive } from 'lucide-react';

import { PageHeader, PageTabs, SubTabs, type PageTab } from '@/components/ui';
import { formatDate } from '@/lib/format';
import AppLayout from '@/layouts/AppLayout';
import type { Client } from '@/types';

/// The client page shell. Module tabs render inside it, so every module's tab looks native...
export default function ClientLayout({
    client,
    actions,
    children,
}: {
    client: Client;
    actions?: ReactNode;
    children: ReactNode;
}) {
    const path = usePage().url.split('?')[0];
    const overview = `/clients/${client.id}`;
    const tabs = [{ label: 'Overview', href: overview }, ...useClientTabs()];
    const active =
        tabs.find((tab) => tab.href === path) ??
        tabs.filter((tab) => tab.href !== overview && path.startsWith(tab.href + '/')).pop();
    const top = groupTabs(tabs);
    const activeTop = top.find((entry) => entry.tabs.some((tab) => tab.href === active?.href));

    return (
        <AppLayout title={client.name}>
            <PageHeader title={client.name} actions={actions} />
            {client.archived_at && (
                <div className="mb-4 flex items-center gap-2 rounded-lg border bg-muted/50 px-4 py-2.5 text-sm text-muted-foreground">
                    <Archive className="size-4 shrink-0" aria-hidden />
                    Archived on {formatDate(client.archived_at)}. It's hidden from the clients list and from the client
                    choices on new work.
                </div>
            )}
            <PageTabs label="Client sections" tabs={top} current={activeTop?.href} />
            {activeTop && activeTop.tabs.length > 1 && (
                <SubTabs label={activeTop.label} tabs={activeTop.tabs} current={active?.href} />
            )}
            {children}
        </AppLayout>
    );
}

type ClientTab = PageTab & { group?: string };

function useClientTabs(): ClientTab[] {
    const { props } = usePage<{ client_tabs?: ClientTab[] }>();

    return props.client_tabs ?? [];
}

/**
 * Folds the tabs into one top-level entry per group, linked to the group's first tab, so the row
 * stays short however many modules add tabs. A group with only one tab the person can see shows
 * that tab under its own name.
 */
function groupTabs(tabs: ClientTab[]): (PageTab & { tabs: PageTab[] })[] {
    const top: (PageTab & { tabs: PageTab[]; group?: string })[] = [];
    for (const tab of tabs) {
        const entry = tab.group ? top.find((t) => t.group === tab.group) : undefined;
        if (entry) entry.tabs.push(tab);
        else top.push({ label: tab.label, href: tab.href, group: tab.group, tabs: [tab] });
    }

    return top.map((entry) =>
        entry.tabs.length > 1
            ? { ...entry, label: entry.group ?? entry.label, title: entry.tabs.map((tab) => tab.label).join(', ') }
            : entry,
    );
}
