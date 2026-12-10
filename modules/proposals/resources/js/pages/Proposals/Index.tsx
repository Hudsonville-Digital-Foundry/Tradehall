import { Link } from '@inertiajs/react';
import { Ban, Eye, Pencil, Trash2 } from 'lucide-react';

import type { CustomFieldList } from '@/components/CustomFields';
import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';
import type { ListState } from '@/types';

import StatusBadge from './StatusBadge';
import type { Proposal } from './types';

interface Props {
    custom_fields: CustomFieldList;
    proposals: Proposal[];
    list: ListState;
    can_manage: boolean;
    today: string;
}

export default function ProposalsIndex({ custom_fields, proposals, list, can_manage, today }: Props) {
    const columns: Column<Proposal>[] = [
        {
            key: 'title',
            header: 'Proposal',
            sort: 'title',
            cell: (proposal) => (
                <div>
                    <Link
                        href={`/proposals/${proposal.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {proposal.title}
                    </Link>
                    <div className="text-xs text-muted-foreground">
                        {proposal.number}
                        <span className="sm:hidden">{proposal.client && ` · ${proposal.client.name}`}</span>
                    </div>
                </div>
            ),
        },
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            hideOnPhones: true,
            cell: (proposal) =>
                proposal.client && (
                    <Link href={`/clients/${proposal.client.id}`} className="hover:underline">
                        {proposal.client.name}
                    </Link>
                ),
        },
        {
            key: 'expires',
            header: 'Valid until',
            sort: 'expires',
            hideOnPhones: true,
            cell: (proposal) => <span className="whitespace-nowrap">{formatDate(proposal.expires_on)}</span>,
        },
        { key: 'status', header: 'Status', cell: (proposal) => <StatusBadge proposal={proposal} today={today} /> },
        {
            key: 'total',
            header: 'Total',
            sort: 'total',
            sortFirst: 'desc',
            align: 'right',
            cell: (proposal) => formatMoney(proposal.total),
        },
    ];

    return (
        <AppLayout title="Proposals">
            <PageHeader
                title="Proposals"
                description="A scope, pricing, and contract the client accepts and signs in one step."
                actions={can_manage && <ButtonLink href="/proposals/create">New proposal</ButtonLink>}
            />
            <DataTable
                list={list}
                rows={proposals}
                columns={columns}
                rowKey={(proposal) => proposal.id}
                customFields={custom_fields}
                empty="No proposals yet."
                rowActions={(proposal) => [
                    { label: 'Open', icon: Eye, href: `/proposals/${proposal.id}` },
                    can_manage &&
                        proposal.status === 'draft' && {
                            label: 'Edit',
                            icon: Pencil,
                            href: `/proposals/${proposal.id}/edit`,
                        },
                    '-',
                    can_manage &&
                        proposal.status === 'sent' && {
                            label: 'Withdraw',
                            icon: Ban,
                            destructive: true,
                            method: 'post',
                            href: `/proposals/${proposal.id}/withdraw`,
                            confirm: {
                                title: `Withdraw ${proposal.title}?`,
                                description: 'The client can no longer accept it. It stays in the list as withdrawn.',
                            },
                        },
                    can_manage &&
                        proposal.status === 'draft' && {
                            label: 'Delete draft',
                            icon: Trash2,
                            destructive: true,
                            method: 'delete',
                            href: `/proposals/${proposal.id}`,
                            confirm: {
                                title: `Delete ${proposal.title}?`,
                                description: 'The draft is removed for good.',
                            },
                        },
                ]}
            />
        </AppLayout>
    );
}
