import { Link } from '@inertiajs/react';

import BrandName, { useBrandName } from '@/components/BrandName';
import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import StatusBadge from '../StatusBadge';
import type { Invoice } from '../types';

export default function PortalInvoices({ invoices }: { invoices: Invoice[] }) {
    const brandName = useBrandName(invoices);
    return (
        <AppLayout title="Invoices">
            <PageHeader title="Invoices" />
            <Panel>
                <Table
                    headers={['Number', 'Issued', 'Due', 'Status', 'Total']}
                    hideOnPhones={[2]}
                    empty="No invoices yet."
                >
                    {invoices.map((invoice) => (
                        <tr key={invoice.id}>
                            <Cell>
                                <Link
                                    href={`/portal/invoices/${invoice.id}`}
                                    className="font-medium whitespace-nowrap text-primary hover:underline"
                                >
                                    {invoice.number}
                                </Link>
                                <BrandName name={brandName(invoice.client_id)} />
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
        </AppLayout>
    );
}
