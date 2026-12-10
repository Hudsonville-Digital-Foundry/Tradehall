import { router } from '@inertiajs/react';

import { Badge, Button } from '@/components/ui';
import { formatMoney } from '@/lib/format';

export interface Totals {
    from: string;
    to: string;
    days: number;
    orders: number;
    net_sales: string;
    net_sales_uncosted: string;
    cost: string;
    gross_profit: string;
}

export interface StoreRow {
    id: number;
    client_id: number;
    client?: { id: number; name: string };
    website_id: number | null;
    name: string;
    shop: string;
    app_client_id: string;
    connected: boolean;
    connected_at: string | null;
    scopes: string | null;
    currency: string | null;
    timezone: string | null;
    synced_at: string | null;
    last_error: string | null;
    share_percent: string | null;
    share_starts_on: string | null;
    exclude_pos: boolean;
    contract_id: number | null;
    contract: { id: number; number: string; title: string; status: string; signed_at: string | null } | null;
    last_30_days: Totals;
    uncosted_percent: number;
}

export type ShareStatus = 'draft' | 'approved' | 'skipped';

export interface Share {
    id: number;
    store_id: number;
    client_id: number;
    month: string;
    orders: number;
    net_sales: string;
    net_sales_uncosted: string;
    cost: string;
    gross_profit: string;
    percent: string;
    amount: string;
    status: ShareStatus;
    note: string | null;
    decided_at: string | null;
    store?: { id: number; name: string; shop: string };
}

export function monthName(month: string): string {
    return new Date(`${month}-01T00:00:00`).toLocaleDateString('en-US', {
        month: 'long',
        year: 'numeric',
    });
}

export function percent(value: string | null): string {
    return value === null ? '' : `${Number(value)}%`;
}

export function StatusBadge({ status }: { status: ShareStatus }) {
    const variant = status === 'draft' ? 'warning' : status === 'approved' ? 'success' : 'secondary';
    const label = status === 'draft' ? 'To review' : status === 'approved' ? 'Approved' : 'Skipped';

    return <Badge variant={variant}>{label}</Badge>;
}

export function ShareFigures({ share }: { share: Share }) {
    const uncosted = Number(share.net_sales_uncosted);

    return (
        <div className="text-xs text-muted-foreground">
            {percent(share.percent)} of {formatMoney(share.gross_profit)} gross profit on {formatMoney(share.net_sales)}{' '}
            net sales
            {uncosted > 0 && (
                <span className="text-warning"> · {formatMoney(uncosted)} of sales had no cost and aren't counted</span>
            )}
        </div>
    );
}

export function DecideButtons({ share, unsigned = false }: { share: Share; unsigned?: boolean }) {
    const decide = (status: 'approved' | 'skipped') => {
        if (status === 'approved') {
            if (
                !confirm(
                    `Approve ${formatMoney(share.amount)} for ${monthName(share.month)}? It goes on the client's next invoice.`,
                )
            ) {
                return;
            }
            router.put(`/shopify/shares/${share.id}`, { status }, { preserveScroll: true });
            return;
        }
        const note = prompt('Why skip this month? (optional)');
        if (note === null) {
            return;
        }
        router.put(`/shopify/shares/${share.id}`, { status, note: note || null }, { preserveScroll: true });
    };

    return (
        <div className="flex flex-wrap justify-end gap-2">
            <Button
                size="sm"
                disabled={unsigned}
                title={unsigned ? 'Link a signed contract to the store first' : undefined}
                onClick={() => decide('approved')}
            >
                Approve
            </Button>
            <Button size="sm" variant="ghost" onClick={() => decide('skipped')}>
                Skip
            </Button>
        </div>
    );
}
