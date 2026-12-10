import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';

import { DecideButtons, monthName, percent, type Share, ShareFigures, type StoreRow } from './shared';

interface Props {
    stores: StoreRow[];
    drafts: Share[];
    can_manage: boolean;
    can_approve: boolean;
}

export default function ShopifyIndex({ stores, drafts, can_manage, can_approve }: Props) {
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
                                        <DecideButtons share={share} />
                                    </Cell>
                                </tr>
                            ))}
                        </Table>
                    </Panel>
                )}
                <Panel>
                    <Table
                        headers={['Store', 'Net sales, 30 days', 'Gross profit', 'Share']}
                        hideOnPhones={[3, 4]}
                        empty="No stores yet. Add a client's Shopify store to read its sales."
                    >
                        {stores.map((store) => (
                            <tr key={store.id}>
                                <Cell>
                                    <Link
                                        href={`/shopify/${store.id}`}
                                        className="font-medium text-primary hover:underline"
                                    >
                                        {store.name}
                                    </Link>
                                    <div className="text-xs text-muted-foreground">
                                        {store.client?.name} · {store.shop}
                                    </div>
                                    {!store.connected && <div className="text-xs text-warning">Not connected</div>}
                                    {store.last_error && (
                                        <div className="text-xs text-destructive">{store.last_error}</div>
                                    )}
                                </Cell>
                                <Cell>
                                    {formatMoney(store.last_30_days.net_sales)}
                                    <div className="text-xs text-muted-foreground">
                                        {store.last_30_days.orders} orders
                                    </div>
                                </Cell>
                                <Cell>
                                    {formatMoney(store.last_30_days.gross_profit)}
                                    {store.uncosted_percent >= 1 && (
                                        <div className="text-xs text-warning">
                                            {store.uncosted_percent}% of sales have no cost
                                        </div>
                                    )}
                                </Cell>
                                <Cell>
                                    {store.share_percent ? `${percent(store.share_percent)} of gross profit` : 'None'}
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
            </div>
        </AppLayout>
    );
}
