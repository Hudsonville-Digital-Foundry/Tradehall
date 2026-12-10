import { Link, router } from '@inertiajs/react';

import { Button, ButtonLink, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import { formatDate, formatMoney } from '@/lib/format';
import type { Client } from '@/types';

import QuoteBadge from './Quotes/QuoteBadge';
import type { Quote } from './Quotes/types';
import StatusBadge from './StatusBadge';
import type { Invoice } from './types';

interface BillableItem {
    id: number;
    source: string;
    description: string;
    quantity: string;
    unit_price: string;
}

interface RecurringPlan {
    id: number;
    interval: 'monthly' | 'quarterly' | 'yearly';
    next_on: string;
    ends_on: string | null;
    description: string;
    amount: string;
}

interface Props {
    client: Client;
    invoices: Invoice[];
    unbilled: BillableItem[];
    /** Each module's name by its ID, for the From column. */
    sources?: Record<string, string>;
    recurring: RecurringPlan[];
    quotes: Quote[];
    can_manage: boolean;
    today: string;
}

const every = { monthly: 'Monthly', quarterly: 'Quarterly', yearly: 'Yearly' };

export default function ClientInvoices({
    client,
    invoices,
    unbilled,
    sources = {},
    recurring,
    quotes,
    can_manage,
    today,
}: Props) {
    const unbilledTotal = unbilled.reduce((sum, item) => sum + Number(item.quantity) * Number(item.unit_price), 0);

    return (
        <ClientLayout client={client}>
            <div className="space-y-6">
                <Panel
                    title="Unbilled work"
                    actions={
                        can_manage &&
                        unbilled.length > 0 && (
                            <Button onClick={() => router.post(`/clients/${client.id}/invoices`)}>
                                Invoice {formatMoney(unbilledTotal)}
                            </Button>
                        )
                    }
                >
                    <Table
                        headers={['From', 'Description', 'Qty', 'Price']}
                        hideOnPhones={[1]}
                        empty="Nothing waiting to be billed."
                    >
                        {unbilled.map((item) => (
                            <tr key={item.id}>
                                <Cell className="text-muted-foreground">{sources[item.source] ?? item.source}</Cell>
                                <Cell>{item.description}</Cell>
                                <Cell>{Number(item.quantity)}</Cell>
                                <Cell>{formatMoney(item.unit_price)}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
                <Panel
                    title="Recurring"
                    actions={
                        can_manage && (
                            <ButtonLink href={`/clients/${client.id}/recurring/create`} variant="outline">
                                New recurring invoice
                            </ButtonLink>
                        )
                    }
                >
                    <Table
                        headers={['Billed', 'For', 'Next invoice', 'Amount', '']}
                        hideOnPhones={[3]}
                        empty="No recurring invoices."
                    >
                        {recurring.map((plan) => (
                            <tr key={plan.id}>
                                <Cell>{every[plan.interval]}</Cell>
                                <Cell>
                                    {plan.description}
                                    {plan.ends_on && (
                                        <span className="block text-xs text-muted-foreground">
                                            Ends {formatDate(plan.ends_on)}
                                        </span>
                                    )}
                                </Cell>
                                <Cell>{formatDate(plan.next_on)}</Cell>
                                <Cell className="text-right">{formatMoney(plan.amount)}</Cell>
                                <Cell className="text-right">
                                    {can_manage && (
                                        <button
                                            type="button"
                                            className="text-sm text-muted-foreground hover:text-destructive"
                                            onClick={() => router.delete(`/recurring/${plan.id}`)}
                                        >
                                            Stop
                                        </button>
                                    )}
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
                <Panel
                    title="Invoices"
                    actions={
                        can_manage && (
                            <ButtonLink href={`/invoices/create?client=${client.id}`} variant="outline">
                                New invoice
                            </ButtonLink>
                        )
                    }
                >
                    <Table
                        headers={['Number', 'Issued', 'Due', 'Status', 'Total']}
                        hideOnPhones={[2]}
                        empty="No invoices yet."
                    >
                        {invoices.map((invoice) => (
                            <tr key={invoice.id}>
                                <Cell>
                                    <Link
                                        href={`/invoices/${invoice.id}`}
                                        className="font-medium whitespace-nowrap text-primary hover:underline"
                                    >
                                        {invoice.number}
                                    </Link>
                                </Cell>
                                <Cell>{formatDate(invoice.issued_on)}</Cell>
                                <Cell>{formatDate(invoice.due_on)}</Cell>
                                <Cell>
                                    <StatusBadge invoice={invoice} />
                                </Cell>
                                <Cell className="text-right">{formatMoney(invoice.total)}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
                <Panel
                    title="Quotes"
                    actions={
                        can_manage && (
                            <ButtonLink href={`/quotes/create?client=${client.id}`} variant="outline">
                                New quote
                            </ButtonLink>
                        )
                    }
                >
                    <Table
                        headers={['Number', 'Issued', 'Valid until', 'Status', 'Total']}
                        hideOnPhones={[2]}
                        empty="No quotes yet."
                    >
                        {quotes.map((quote) => (
                            <tr key={quote.id}>
                                <Cell>
                                    <Link
                                        href={`/quotes/${quote.id}`}
                                        className="font-medium whitespace-nowrap text-primary hover:underline"
                                    >
                                        {quote.number}
                                    </Link>
                                </Cell>
                                <Cell>{formatDate(quote.issued_on)}</Cell>
                                <Cell>{formatDate(quote.expires_on)}</Cell>
                                <Cell>
                                    <QuoteBadge quote={quote} today={today} />
                                </Cell>
                                <Cell className="text-right">{formatMoney(quote.total)}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
            </div>
        </ClientLayout>
    );
}
