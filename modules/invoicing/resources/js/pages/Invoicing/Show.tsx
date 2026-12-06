import { Link, router } from '@inertiajs/react';

import { Button, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { Client } from '@/types';

import LinesTable from './LinesTable';
import StatusBadge from './StatusBadge';
import { documentLink, type Invoice, type InvoiceLine } from './types';

interface Props {
    invoice: Invoice;
    client: Client;
    lines: InvoiceLine[];
    can_manage: boolean;
}

export default function InvoicesShow({ invoice, client, lines, can_manage }: Props) {
    return (
        <AppLayout title={invoice.number}>
            <PageHeader
                title={invoice.number}
                description={
                    <>
                        <Link href={`/clients/${client.id}/invoices`} className="text-amber-800 hover:underline">
                            {client.name}
                        </Link>{' '}
                        · Issued {formatDate(invoice.issued_on)} · Due {formatDate(invoice.due_on)}
                    </>
                }
                actions={
                    <>
                        <a
                            href={documentLink(invoice).href}
                            target="_blank"
                            rel="noreferrer"
                            className="rounded-md border border-stone-300 bg-white px-3 py-2 text-sm font-medium text-stone-700 hover:bg-stone-50"
                        >
                            {documentLink(invoice).label}
                        </a>
                        {can_manage && invoice.status === 'open' && (
                            <Button onClick={() => router.post(`/invoices/${invoice.id}/payment`)}>Mark paid</Button>
                        )}
                    </>
                }
            />
            <Panel title="Line items" actions={<StatusBadge invoice={invoice} />}>
                <LinesTable invoice={invoice} lines={lines} />
                {invoice.notes && <p className="mt-4 text-sm whitespace-pre-line text-stone-600">{invoice.notes}</p>}
            </Panel>
        </AppLayout>
    );
}
