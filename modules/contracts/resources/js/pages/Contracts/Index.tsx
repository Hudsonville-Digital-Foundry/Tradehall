import { Link } from '@inertiajs/react';
import { Ban, Eye, Pencil, Trash2 } from 'lucide-react';

import type { CustomFieldList } from '@/components/CustomFields';
import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { ListState } from '@/types';

import StatusBadge from './StatusBadge';
import type { Contract } from './types';

export default function ContractsIndex({
    contracts,
    list,
    can_manage,
    custom_fields,
}: {
    contracts: Contract[];
    list: ListState;
    can_manage: boolean;
    custom_fields: CustomFieldList;
}) {
    const dateCell = (value: string | null) =>
        value ? (
            <span className="whitespace-nowrap">{formatDate(value)}</span>
        ) : (
            <span className="text-muted-foreground">Not yet</span>
        );
    const columns: Column<Contract>[] = [
        {
            key: 'title',
            header: 'Contract',
            sort: 'title',
            cell: (contract) => (
                <div>
                    <Link
                        href={`/contracts/${contract.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {contract.title}
                    </Link>
                    <div className="text-xs text-muted-foreground">
                        {contract.number}
                        <span className="sm:hidden">{contract.client && ` · ${contract.client.name}`}</span>
                    </div>
                </div>
            ),
        },
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            hideOnPhones: true,
            cell: (contract) =>
                contract.client && (
                    <Link href={`/clients/${contract.client.id}`} className="hover:underline">
                        {contract.client.name}
                    </Link>
                ),
        },
        {
            key: 'sent',
            header: 'Sent',
            sort: 'sent',
            sortFirst: 'desc',
            hideOnPhones: true,
            cell: (contract) => dateCell(contract.sent_at),
        },
        {
            key: 'signed',
            header: 'Signed',
            sort: 'signed',
            sortFirst: 'desc',
            hideOnPhones: true,
            cell: (contract) => dateCell(contract.signed_at),
        },
        { key: 'status', header: 'Status', cell: (contract) => <StatusBadge status={contract.status} /> },
    ];

    return (
        <AppLayout title="Contracts">
            <PageHeader
                title="Contracts"
                actions={
                    can_manage && (
                        <>
                            <ButtonLink href="/contract-templates" variant="outline">
                                Templates
                            </ButtonLink>
                            <ButtonLink href="/contracts/create">New contract</ButtonLink>
                        </>
                    )
                }
            />
            <DataTable
                list={list}
                rows={contracts}
                columns={columns}
                rowKey={(contract) => contract.id}
                customFields={custom_fields}
                empty="No contracts yet."
                rowActions={(contract) => [
                    { label: 'Open', icon: Eye, href: `/contracts/${contract.id}` },
                    can_manage &&
                        contract.status === 'draft' && {
                            label: 'Edit',
                            icon: Pencil,
                            href: `/contracts/${contract.id}/edit`,
                        },
                    '-',
                    can_manage &&
                        contract.status === 'sent' && {
                            label: 'Withdraw',
                            icon: Ban,
                            destructive: true,
                            method: 'post',
                            href: `/contracts/${contract.id}/withdraw`,
                            confirm: {
                                title: `Withdraw ${contract.title}?`,
                                description: 'The client can no longer sign it. It stays in the list as withdrawn.',
                            },
                        },
                    can_manage &&
                        contract.status === 'draft' && {
                            label: 'Delete draft',
                            icon: Trash2,
                            destructive: true,
                            method: 'delete',
                            href: `/contracts/${contract.id}`,
                            confirm: {
                                title: `Delete ${contract.title}?`,
                                description: 'The draft is removed for good.',
                            },
                        },
                ]}
            />
        </AppLayout>
    );
}
