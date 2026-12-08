import { Link } from '@inertiajs/react';

import { CustomFieldFilters, type CustomFieldList, listColumns } from '@/components/CustomFields';
import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import StatusBadge from './StatusBadge';
import { type Invoice, isOverdue } from './types';

interface Props {
    custom_fields: CustomFieldList;
    invoices: Invoice[];
    monthly_revenue: string;
    /** What open invoices still owe after partial payments, matching the dashboard. */
    outstanding: string;
    can_create: boolean;
}

function Stat({ label, value }: { label: string; value: string }) {
    return (
        <div className="rounded-lg border border-border bg-card px-4 py-3">
            <div className="text-xs font-medium tracking-wide text-muted-foreground uppercase">{label}</div>
            <div className="mt-1 text-xl font-semibold text-foreground">{value}</div>
        </div>
    );
}

export default function InvoicesIndex({ custom_fields, invoices, monthly_revenue, outstanding, can_create }: Props) {
    const columns = listColumns(custom_fields);
    const open = invoices.filter((invoice) => invoice.status === 'open');
    const overdue = open.filter(isOverdue);

    return (
        <AppLayout title="Invoices">
            <PageHeader
                title="Invoices"
                actions={can_create && <ButtonLink href="/invoices/create">New invoice</ButtonLink>}
            />
            <div className="mb-6 grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4">
                <Stat label="Recurring per month" value={formatMoney(monthly_revenue)} />
                <Stat label="Outstanding" value={formatMoney(outstanding)} />
                <Stat label="Overdue" value={`${overdue.length} invoice${overdue.length === 1 ? '' : 's'}`} />
            </div>
            <CustomFieldFilters list={custom_fields} />
            <Panel>
                <Table
                    headers={['Number', 'Client', 'Issued', 'Due', 'Status', 'Total', ...columns.headers]}
                    hideOnPhones={[3, 4]}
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
                            <Cell>{invoice.client?.name}</Cell>
                            <Cell>{formatDate(invoice.issued_on)}</Cell>
                            <Cell>{formatDate(invoice.due_on)}</Cell>
                            <Cell>
                                <StatusBadge invoice={invoice} />
                            </Cell>
                            <Cell className="text-right">{formatMoney(invoice.total)}</Cell>
                            {columns.cells(invoice.id)}
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
