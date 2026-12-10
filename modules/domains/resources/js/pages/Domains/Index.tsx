import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import { Badge, Button, ButtonLink, Cell, Input, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { cn } from '@/lib/utils';

import { type DomainRow, ExpiryBadge, RenewBadge, expires } from './shared';

interface Props {
    domains: DomainRow[];
    view: 'all' | 'renewals' | 'unassigned' | 'missing' | 'excluded';
    q: string;
    counts: Record<string, number>;
    connected: boolean;
    can_manage: boolean;
}

const tabs = [
    { key: 'all', label: 'All' },
    { key: 'renewals', label: 'Renewing in 60 days' },
    { key: 'unassigned', label: 'Unassigned' },
    { key: 'missing', label: 'Missing' },
    { key: 'excluded', label: 'Excluded' },
] as const;

export default function DomainsIndex({ domains, view, q, counts, connected, can_manage }: Props) {
    const [search, setSearch] = useState(q);
    const go = (next: string, query = search) =>
        router.get(
            '/domains',
            { ...(next !== 'all' && { view: next }), ...(query && { q: query }) },
            { preserveState: true },
        );

    return (
        <AppLayout title="Domains">
            <PageHeader
                title="Domains"
                description="Registrations and DNS from your connected Cloudflare accounts and Namecheap."
                actions={
                    can_manage &&
                    (connected ? (
                        <Button
                            variant="outline"
                            onClick={() => router.post('/domain-syncs', {}, { preserveScroll: true })}
                        >
                            Sync now
                        </Button>
                    ) : (
                        <ButtonLink href="/settings/domains">Connect a registrar</ButtonLink>
                    ))
                }
            />
            <div className="mb-4 flex flex-wrap items-center gap-2">
                <div className="flex flex-wrap gap-1 rounded-lg bg-muted p-1">
                    {tabs
                        .filter(
                            (tab) =>
                                !(tab.key === 'missing' || tab.key === 'excluded') ||
                                counts[tab.key] > 0 ||
                                view === tab.key,
                        )
                        .map((tab) => (
                            <button
                                key={tab.key}
                                type="button"
                                onClick={() => go(tab.key)}
                                className={cn(
                                    'rounded-md px-3 py-1.5 text-sm font-medium text-muted-foreground transition-colors',
                                    view === tab.key && 'bg-background text-foreground shadow-sm',
                                )}
                            >
                                {tab.label}
                                <span className="ml-1.5 text-xs text-muted-foreground">{counts[tab.key] ?? 0}</span>
                            </button>
                        ))}
                </div>
                <form
                    className="ml-auto w-full sm:w-64"
                    onSubmit={(event) => {
                        event.preventDefault();
                        go(view);
                    }}
                >
                    <Input
                        type="search"
                        placeholder="Find a domain"
                        value={search}
                        onChange={(event) => setSearch(event.target.value)}
                    />
                </form>
            </div>
            <Panel>
                {!connected && domains.length === 0 ? (
                    <p className="py-6 text-center text-sm text-muted-foreground">
                        No Cloudflare or Namecheap account is connected yet.{' '}
                        {can_manage && (
                            <Link href="/settings/domains" className="text-primary hover:underline">
                                Connect one in Settings
                            </Link>
                        )}
                    </p>
                ) : (
                    <Table
                        headers={['Domain', 'Client', 'Expires', 'Renewal', 'Account']}
                        hideOnPhones={[2, 4, 5]}
                        empty={view === 'all' ? 'No domains yet. They appear after the first sync.' : 'Nothing here.'}
                    >
                        {domains.map((domain) => (
                            <tr key={domain.id}>
                                <Cell>
                                    <Link
                                        href={`/domains/${domain.id}`}
                                        className="font-medium break-all text-primary hover:underline"
                                    >
                                        {domain.name}
                                    </Link>
                                    <div className="mt-0.5 flex flex-wrap gap-1 sm:hidden">
                                        <span className="text-xs text-muted-foreground">
                                            {domain.client?.name ?? 'Not assigned'}
                                        </span>
                                    </div>
                                    {domain.missing_since && (
                                        <Badge variant="destructive" className="mt-1">
                                            Not in its account
                                        </Badge>
                                    )}
                                </Cell>
                                <Cell>
                                    {domain.client ? (
                                        <Link href={`/clients/${domain.client.id}`} className="hover:underline">
                                            {domain.client.name}
                                        </Link>
                                    ) : (
                                        <span className="text-muted-foreground">Not assigned</span>
                                    )}
                                </Cell>
                                <Cell>
                                    <div className="whitespace-nowrap">{expires(domain.expires_on)}</div>
                                    <ExpiryBadge days_left={domain.days_left} auto_renew={domain.auto_renew} />
                                    {domain.auto_renew !== true && (
                                        <div className="mt-1 sm:hidden">
                                            <RenewBadge auto_renew={domain.auto_renew} registrar={domain.registrar} />
                                        </div>
                                    )}
                                </Cell>
                                <Cell>
                                    <RenewBadge auto_renew={domain.auto_renew} registrar={domain.registrar} />
                                </Cell>
                                <Cell className="text-muted-foreground">
                                    {domain.account_name ?? (domain.registrar === 'namecheap' ? 'Namecheap' : null)}
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                )}
            </Panel>
        </AppLayout>
    );
}
