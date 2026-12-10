import { Link, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { Archive } from 'lucide-react';

import { PageHeader } from '@/components/ui';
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
    const { url } = usePage();
    const tabs = [{ label: 'Overview', href: `/clients/${client.id}` }, ...useClientTabs()];

    return (
        <AppLayout title={client.name}>
            <PageHeader
                title={client.name}
                description={[client.email, client.phone].filter(Boolean).join(' · ')}
                actions={actions}
            />
            {client.archived_at && (
                <div className="mb-4 flex items-center gap-2 rounded-lg border bg-muted/50 px-4 py-2.5 text-sm text-muted-foreground">
                    <Archive className="size-4 shrink-0" aria-hidden />
                    Archived on {formatDate(client.archived_at)}. It's hidden from the clients list and from the client
                    choices on new work.
                </div>
            )}
            <nav className="-mx-4 mb-6 flex gap-1 overflow-x-auto border-b border-border px-4 md:mx-0 md:px-0">
                {tabs.map((tab) => (
                    <Link
                        key={tab.href}
                        href={tab.href}
                        className={`-mb-px shrink-0 border-b-2 px-3 py-2 text-sm whitespace-nowrap ${url === tab.href ? 'border-primary font-medium text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground'}`}
                    >
                        {tab.label}
                    </Link>
                ))}
            </nav>
            {children}
        </AppLayout>
    );
}

function useClientTabs() {
    const { props } = usePage<{ client_tabs?: { label: string; href: string }[] }>();

    return props.client_tabs ?? [];
}
