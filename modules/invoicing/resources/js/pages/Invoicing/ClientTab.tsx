import { Link, router } from '@inertiajs/react';

import { Button, ButtonLink, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import { formatDate, formatMoney } from '@/lib/format';
import type { Client } from '@/types';

import StatusBadge from './StatusBadge';
import type { Invoice } from './types';

interface BillableItem {
    id: number;
    source: string;
    description: string;
    quantity: string;
    unit_price: string;
}

interface Props {
    client: Client;
    invoices: Invoice[];
    unbilled: BillableItem[];
    can_manage: boolean;
}

export default function ClientInvoices({ client, invoices, unbilled, can_manage }: Props) {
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
                    <Table headers={['From', 'Description', 'Qty', 'Price']} empty="Nothing waiting to be billed.">
                        {unbilled.map((item) => (
                            <tr key={item.id}>
                                <Cell className="text-stone-500">{item.source}</Cell>
                                <Cell>{item.description}</Cell>
                                <Cell>{Number(item.quantity)}</Cell>
                                <Cell>{formatMoney(item.unit_price)}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
                <Panel
                    title="Invoices"
                    actions={
                        can_manage && (
                            <ButtonLink href={`/invoices/create?client=${client.id}`} variant="secondary">
                                New invoice
                            </ButtonLink>
                        )
                    }
                >
                    <Table headers={['Number', 'Issued', 'Due', 'Status', 'Total']} empty="No invoices yet.">
                        {invoices.map((invoice) => (
                            <tr key={invoice.id}>
                                <Cell>
                                    <Link
                                        href={`/invoices/${invoice.id}`}
                                        className="font-medium text-amber-800 hover:underline"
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
            </div>
        </ClientLayout>
    );
}
