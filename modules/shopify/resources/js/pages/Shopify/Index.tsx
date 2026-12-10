import { Link } from '@inertiajs/react';
import { Eye, Pencil, RefreshCw } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';
import type { ListState } from '@/types';

import { DecideButtons, monthName, percent, type Share, ShareFigures, type StoreRow } from './shared';

interface Props {
    stores: StoreRow[];
    list: ListState;
    drafts: Share[];
    can_manage: boolean;
    can_approve: boolean;
    unsigned_store_ids: number[];
}

export default function ShopifyIndex({ stores, list, drafts, can_manage, can_approve, unsigned_store_ids }: Props) {
    const columns: Column<StoreRow>[] = [
        {
            key: 'name',
            header: 'Store',
            sort: 'name',
            cell: (store) => (
                <div>
                    <Link
                        href={`/shopify/${store.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {store.name}
                    </Link>
                    <div className="text-xs text-muted-foreground">{store.shop}</div>
                    {!store.connected && <div className="text-xs text-warning">Not connected</div>}
                    {store.last_error && <div className="text-xs text-destructive">{store.last_error}</div>}
                </div>
            ),
        },
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            hideOnPhones: true,
            cell: (store) =>
                store.client && (
                    <Link href={`/clients/${store.client.id}`} className="hover:underline">
                        {store.client.name}
                    </Link>
                ),
        },
        {
            key: 'sales',
            header: 'Net sales, 30 days',
            align: 'right',
            cell: (store) => (
                <div>
                    {formatMoney(store.last_30_days.net_sales)}
                    <div className="text-xs text-muted-foreground">{store.last_30_days.orders} orders</div>
                </div>
            ),
        },
        {
            key: 'profit',
            header: 'Gross profit',
            align: 'right',
            hideOnPhones: true,
            cell: (store) => (
                <div>
                    {formatMoney(store.last_30_days.gross_profit)}
                    {store.uncosted_percent >= 1 && (
                        <div className="text-xs text-warning">{store.uncosted_percent}% of sales have no cost</div>
                    )}
                </div>
            ),
        },
        {
            key: 'share',
            header: 'Share',
            hideOnPhones: true,
            cell: (store) => (store.share_percent ? `${percent(store.share_percent)} of gross profit` : 'None'),
        },
    ];

    return (
        <AppLayout title="Shopify">
            <PageHeader
                title="Shopify"
                description="Client stores' sales and gross profit, and the revenue shares they pay."
                actions={can_manage && <ButtonLink href="/shopify/create">New store</ButtonLink>}
            />
            <div className="space-y-6">
                {can_approve && drafts.length > 0 && (
                    <Panel
                        title="Revenue shares to review"
                        description="Approving one adds it to the client's next invoice."
                    >
                        <Table headers={['Month', 'Store', 'Amount', '']} hideOnPhones={[2]}>
                            {drafts.map((share) => (
                                <tr key={share.id}>
                                    <Cell>
                                        <div className="font-medium">{monthName(share.month)}</div>
                                        <ShareFigures share={share} />
                                    </Cell>
                                    <Cell>
                                        {share.store && (
                                            <Link
                                                href={`/shopify/${share.store.id}`}
                                                className="text-primary hover:underline"
                                            >
                                                {share.store.name}
                                            </Link>
                                        )}
                                    </Cell>
                                    <Cell className="font-medium">{formatMoney(share.amount)}</Cell>
                                    <Cell>
                                        <DecideButtons
                                            share={share}
                                            unsigned={unsigned_store_ids.includes(share.store_id)}
                                        />
                                        {unsigned_store_ids.includes(share.store_id) && (
                                            <div className="mt-1 text-right text-xs text-warning">
                                                Needs a signed contract
                                            </div>
                                        )}
                                    </Cell>
                                </tr>
                            ))}
                        </Table>
                    </Panel>
                )}
                <DataTable
                    list={list}
                    rows={stores}
                    columns={columns}
                    rowKey={(store) => store.id}
                    empty="No stores yet. Add a client's Shopify store to read its sales."
                    rowActions={(store) => [
                        { label: 'Open', icon: Eye, href: `/shopify/${store.id}` },
                        can_manage && { label: 'Edit', icon: Pencil, href: `/shopify/${store.id}/edit` },
                        can_manage &&
                            store.connected && {
                                label: 'Sync sales now',
                                icon: RefreshCw,
                                method: 'post',
                                href: `/shopify/${store.id}/syncs`,
                            },
                    ]}
                />
            </div>
        </AppLayout>
    );
}
