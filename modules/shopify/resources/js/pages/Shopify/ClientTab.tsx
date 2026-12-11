import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import { formatMoney } from '@/lib/format';
import type { Client } from '@/types';

import { percent, type StoreRow } from './shared';

export default function ClientShopify({
    client,
    stores,
    can_manage,
}: {
    client: Client;
    stores: StoreRow[];
    can_manage: boolean;
}) {
    return (
        <ClientLayout client={client}>
            <Panel
                title="Shopify"
                actions={can_manage && <ButtonLink href={`/shopify/create?client=${client.id}`}>New store</ButtonLink>}
            >
                <Table
                    headers={['Store', 'Net sales, 30 days', 'Gross profit', 'Share']}
                    hideOnPhones={[3, 4]}
                    empty="No stores yet."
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
                                <div className="text-xs text-muted-foreground">{store.shop}</div>
                                {!store.connected && <div className="text-xs text-warning">Not connected</div>}
                            </Cell>
                            <Cell>
                                {formatMoney(store.last_30_days.net_sales)}
                                <div className="text-xs text-muted-foreground">{store.last_30_days.orders} orders</div>
                            </Cell>
                            <Cell>{formatMoney(store.last_30_days.gross_profit)}</Cell>
                            <Cell>
                                {store.share_percent ? `${percent(store.share_percent)} of gross profit` : 'None'}
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </ClientLayout>
    );
}
