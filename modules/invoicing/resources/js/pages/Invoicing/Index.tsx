import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import StatusBadge from './StatusBadge';
import type { Invoice } from './types';

export default function InvoicesIndex({ invoices, can_create }: { invoices: Invoice[]; can_create: boolean }) {
    return (
        <AppLayout title="Invoices">
            <PageHeader
                title="Invoices"
                actions={can_create && <ButtonLink href="/invoices/create">New invoice</ButtonLink>}
            />
            <Panel>
                <Table headers={['Number', 'Client', 'Issued', 'Due', 'Status', 'Total']} empty="No invoices yet.">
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
                            <Cell>{invoice.client?.name}</Cell>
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
        </AppLayout>
    );
}
