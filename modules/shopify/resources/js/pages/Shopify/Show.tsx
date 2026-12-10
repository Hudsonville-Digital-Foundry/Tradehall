import { router, useForm } from '@inertiajs/react';

import { Button, ButtonLink, Cell, Field, Input, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatDateTime, formatMoney } from '@/lib/format';

import { type Setup, SetupSteps } from './Setup';
import {
    DecideButtons,
    monthName,
    percent,
    type Share,
    ShareFigures,
    StatusBadge,
    type StoreRow,
    type Totals,
} from './shared';

interface Props {
    store: StoreRow;
    months: {
        month: string;
        label: string;
        totals: Totals;
        uncosted_percent: number;
    }[];
    shares: Share[];
    can_manage: boolean;
    can_approve: boolean;
    setup: Setup;
    last_month: string;
}

export default function ShopifyShow({ store, months, shares, can_manage, can_approve, setup, last_month }: Props) {
    const calculate = useForm({ month: last_month });
    const remove = () => {
        if (
            confirm(
                `Remove ${store.name}? Its saved sales and shares go too; shares already billed stay on their invoices.`,
            )
        ) {
            router.delete(`/shopify/${store.id}`);
        }
    };

    return (
        <AppLayout title={store.name}>
            <PageHeader
                title={store.name}
                description={
                    <>
                        {store.client?.name} · {store.shop}
                        {store.currency && <> · {store.currency}</>}
                    </>
                }
                actions={
                    can_manage && (
                        <>
                            {store.connected && (
                                <Button
                                    variant="outline"
                                    onClick={() =>
                                        router.post(`/shopify/${store.id}/syncs`, {}, { preserveScroll: true })
                                    }
                                >
                                    Read sales now
                                </Button>
                            )}
                            <ButtonLink variant="outline" href={`/shopify/${store.id}/edit`}>
                                Edit
                            </ButtonLink>
                            <Button variant="ghost" onClick={remove}>
                                Remove
                            </Button>
                        </>
                    )
                }
            />
            <div className="space-y-6">
                {store.last_error && (
                    <p className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">
                        The last read failed: {store.last_error}
                    </p>
                )}
                {store.uncosted_percent >= 1 && (
                    <p className="rounded-md bg-warning/10 px-3 py-2 text-sm text-warning">
                        {store.uncosted_percent}% of the last 30 days' sales were of items with no cost per item in
                        Shopify. Gross profit, and so the revenue share, leaves those sales out. Fill in each product's
                        cost in Shopify to count them.
                    </p>
                )}
                {store.share_percent && store.contract?.status !== 'signed' && (
                    <p className="rounded-md bg-warning/10 px-3 py-2 text-sm text-warning">
                        {store.contract
                            ? `Shares can't be approved until ${store.contract.number} is signed.`
                            : "Shares can't be approved until a signed contract is linked. Draft one in Contracts, then pick it by editing the store."}
                    </p>
                )}
                {!store.connected ? (
                    <Panel
                        title="Connect the store"
                        actions={
                            can_manage && (
                                <a
                                    href={`/shopify/${store.id}/connect`}
                                    className="inline-flex h-8 items-center rounded-md bg-primary px-3 text-sm font-medium text-primary-foreground hover:bg-primary/90"
                                >
                                    Connect
                                </a>
                            )
                        }
                    >
                        <SetupSteps setup={setup} />
                    </Panel>
                ) : (
                    <Panel title="Connection">
                        <p className="text-sm text-muted-foreground">
                            Connected {store.connected_at && formatDateTime(store.connected_at)}
                            {store.scopes && <> with {store.scopes}</>}
                            {store.synced_at && <>. Sales last read {formatDateTime(store.synced_at)}</>}. Tradehall
                            reads the last three days each night.
                        </p>
                    </Panel>
                )}
                <Panel
                    title="Revenue share"
                    description={
                        store.share_percent
                            ? `${percent(store.share_percent)} of gross profit${store.share_starts_on ? `, from ${formatDate(store.share_starts_on)}` : ''}${store.exclude_pos ? ', without POS sales' : ''}. Last month's is worked out on the 2nd for review.${store.contract ? ` Contract ${store.contract.number}, ${store.contract.status}.` : ''}`
                            : 'This store pays no revenue share. Set one by editing the store.'
                    }
                    actions={
                        can_approve &&
                        store.share_percent && (
                            <form
                                className="flex items-start gap-2"
                                onSubmit={(event) => {
                                    event.preventDefault();
                                    calculate.post(`/shopify/${store.id}/shares`, {
                                        preserveScroll: true,
                                    });
                                }}
                            >
                                <Field label="Month" error={calculate.errors.month}>
                                    <Input
                                        type="month"
                                        className="h-8"
                                        value={calculate.data.month}
                                        onChange={(event) => calculate.setData('month', event.target.value)}
                                    />
                                </Field>
                                <Button
                                    size="sm"
                                    type="submit"
                                    className="field-offset"
                                    disabled={calculate.processing}
                                >
                                    Work out
                                </Button>
                            </form>
                        )
                    }
                >
                    <Table
                        headers={['Month', 'Amount', 'Status', '']}
                        hideOnPhones={[4]}
                        empty="No shares worked out yet."
                    >
                        {shares.map((share) => (
                            <tr key={share.id}>
                                <Cell>
                                    <div className="font-medium">{monthName(share.month)}</div>
                                    <ShareFigures share={share} />
                                    {share.note && <div className="text-xs text-muted-foreground">{share.note}</div>}
                                </Cell>
                                <Cell className="font-medium">{formatMoney(share.amount)}</Cell>
                                <Cell>
                                    <StatusBadge status={share.status} />
                                </Cell>
                                <Cell>
                                    {can_approve && share.status === 'draft' && (
                                        <DecideButtons share={share} unsigned={store.contract?.status !== 'signed'} />
                                    )}
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
                <Panel
                    title="Sales by month"
                    description="From Shopify's analytics: net sales are after discounts and returns, without tax or shipping."
                >
                    <Table
                        headers={['Month', 'Orders', 'Net sales', 'Cost', 'Gross profit']}
                        hideOnPhones={[2, 4]}
                        empty="No sales read yet."
                    >
                        {months.map((row) => (
                            <tr key={row.month}>
                                <Cell>
                                    {row.label}
                                    {row.uncosted_percent >= 1 && (
                                        <div className="text-xs text-warning">
                                            {row.uncosted_percent}% of sales have no cost
                                        </div>
                                    )}
                                </Cell>
                                <Cell>{row.totals.orders}</Cell>
                                <Cell>{formatMoney(row.totals.net_sales)}</Cell>
                                <Cell>{formatMoney(row.totals.cost)}</Cell>
                                <Cell>{formatMoney(row.totals.gross_profit)}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
            </div>
        </AppLayout>
    );
}
