import { Link } from '@inertiajs/react';
import { Eye, Pencil, Trash2 } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { ListState } from '@/types';

import { type AssetRow, kindLabels, makeModel, statusLabels, WarrantyCell } from './shared';

export default function AssetsIndex({
    assets,
    list,
    can_manage,
}: {
    assets: AssetRow[];
    list: ListState;
    can_manage: boolean;
}) {
    const columns: Column<AssetRow>[] = [
        {
            key: 'name',
            header: 'Asset',
            sort: 'name',
            cell: (asset) => (
                <div>
                    <Link
                        href={`/assets/${asset.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {asset.name}
                    </Link>
                    <div className="text-xs text-muted-foreground">
                        {[asset.site, makeModel(asset), asset.serial].filter(Boolean).join(', ')}
                    </div>
                </div>
            ),
        },
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            hideOnPhones: true,
            cell: (asset) =>
                asset.client && (
                    <Link href={`/clients/${asset.client.id}`} className="hover:underline">
                        {asset.client.name}
                    </Link>
                ),
        },
        {
            key: 'kind',
            header: 'Kind',
            sort: 'kind',
            cell: (asset) => (
                <div>
                    {kindLabels[asset.kind]}
                    {asset.status !== 'in_use' && (
                        <div className="text-xs text-muted-foreground">{statusLabels[asset.status]}</div>
                    )}
                </div>
            ),
        },
        {
            key: 'assigned',
            header: 'Assigned to',
            sort: 'assigned',
            hideOnPhones: true,
            cell: (asset) => asset.assigned_to ?? <span className="text-muted-foreground">Nobody</span>,
        },
        {
            key: 'warranty',
            header: 'Warranty',
            sort: 'warranty',
            hideOnPhones: true,
            cell: (asset) => <WarrantyCell asset={asset} />,
        },
    ];

    return (
        <AppLayout title="Assets">
            <PageHeader
                title="Assets"
                description="Client equipment, where it is, who uses it, and when its warranty ends."
                actions={
                    can_manage && (
                        <div className="flex gap-2">
                            <ButtonLink href="/assets/imports/create" variant="outline">
                                Import
                            </ButtonLink>
                            <ButtonLink href="/assets/create">New asset</ButtonLink>
                        </div>
                    )
                }
            />
            <DataTable
                list={list}
                rows={assets}
                columns={columns}
                rowKey={(asset) => asset.id}
                empty="No assets yet. Import a client's equipment list or add one by hand."
                rowActions={(asset) => [
                    { label: 'Open', icon: Eye, href: `/assets/${asset.id}` },
                    can_manage && { label: 'Edit', icon: Pencil, href: `/assets/${asset.id}/edit` },
                    '-',
                    can_manage && {
                        label: 'Delete',
                        icon: Trash2,
                        destructive: true,
                        method: 'delete',
                        href: `/assets/${asset.id}`,
                        confirm: {
                            title: `Delete ${asset.name}?`,
                            description:
                                'This removes the asset and its history for good. To keep its record, edit it and mark it retired instead.',
                        },
                    },
                ]}
            />
        </AppLayout>
    );
}
