import { Link, router } from '@inertiajs/react';
import { Ban, Building2, ExternalLink, Eye, RotateCcw } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { Badge, Button, ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { ListState } from '@/types';

import { type DomainRow, ExpiryBadge, RenewBadge, expires } from './shared';

interface Props {
    domains: DomainRow[];
    list: ListState;
    connected: boolean;
    can_manage: boolean;
}

export default function DomainsIndex({ domains, list, connected, can_manage }: Props) {
    const columns: Column<DomainRow>[] = [
        {
            key: 'name',
            header: 'Domain',
            sort: 'name',
            cell: (domain) => (
                <div>
                    <Link
                        href={`/domains/${domain.id}`}
                        className="font-medium break-all text-foreground hover:text-primary hover:underline"
                    >
                        {domain.name}
                    </Link>
                    <div className="mt-0.5 text-xs text-muted-foreground sm:hidden">
                        {domain.client?.name ?? 'Not assigned'}
                    </div>
                    {domain.missing_since && (
                        <Badge variant="destructive" className="mt-1">
                            Not in its account
                        </Badge>
                    )}
                    {domain.excluded_at && (
                        <Badge variant="secondary" className="mt-1">
                            Excluded
                        </Badge>
                    )}
                </div>
            ),
        },
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            hideOnPhones: true,
            cell: (domain) =>
                domain.client ? (
                    <Link href={`/clients/${domain.client.id}`} className="hover:underline">
                        {domain.client.name}
                    </Link>
                ) : (
                    <span className="text-muted-foreground">Not assigned</span>
                ),
        },
        {
            key: 'expires',
            header: 'Expires',
            sort: 'expires',
            cell: (domain) => (
                <div>
                    <div className="whitespace-nowrap">{expires(domain.expires_on)}</div>
                    <ExpiryBadge days_left={domain.days_left} auto_renew={domain.auto_renew} />
                    {domain.auto_renew !== true && (
                        <div className="mt-1 sm:hidden">
                            <RenewBadge auto_renew={domain.auto_renew} registrar={domain.registrar} />
                        </div>
                    )}
                </div>
            ),
        },
        {
            key: 'renewal',
            header: 'Renewal',
            hideOnPhones: true,
            cell: (domain) => <RenewBadge auto_renew={domain.auto_renew} registrar={domain.registrar} />,
        },
        {
            key: 'account',
            header: 'Account',
            sort: 'account',
            hideOnPhones: true,
            className: 'text-muted-foreground',
            cell: (domain) => domain.account_name ?? (domain.registrar === 'namecheap' ? 'Namecheap' : null),
        },
    ];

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
            <DataTable
                list={list}
                rows={domains}
                columns={columns}
                rowKey={(domain) => domain.id}
                empty={
                    connected ? (
                        'No domains yet. They appear after the first sync.'
                    ) : (
                        <>
                            No Cloudflare or Namecheap account is connected yet.{' '}
                            {can_manage && (
                                <Link href="/settings/domains" className="text-primary hover:underline">
                                    Connect one in Settings
                                </Link>
                            )}
                        </>
                    )
                }
                rowActions={(domain) => [
                    { label: 'Open', icon: Eye, href: `/domains/${domain.id}` },
                    domain.client && { label: 'Go to client', icon: Building2, href: `/clients/${domain.client.id}` },
                    { label: 'Visit the site', icon: ExternalLink, href: `https://${domain.name}`, newTab: true },
                    '-',
                    can_manage &&
                        (domain.excluded_at
                            ? {
                                  label: 'Include again',
                                  icon: RotateCcw,
                                  method: 'delete',
                                  href: `/domains/${domain.id}/exclusion`,
                              }
                            : {
                                  label: 'Exclude from Tradehall',
                                  icon: Ban,
                                  method: 'post',
                                  href: `/domains/${domain.id}/exclusion`,
                                  confirm: {
                                      title: `Exclude ${domain.name}?`,
                                      description:
                                          'Syncs stop updating it, and it gets no reminders, billing, or portal page until you include it again from the Excluded tab.',
                                  },
                              }),
                ]}
            />
        </AppLayout>
    );
}
