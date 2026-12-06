import { Link, router } from '@inertiajs/react';

import { type CustomFieldPanel, CustomFieldsPanel } from '@/components/CustomFields';
import { Button, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { Client } from '@/types';

import LinesTable from './LinesTable';
import StatusBadge from './StatusBadge';
import { documentLink, type Invoice, type InvoiceLine } from './types';

interface Props {
    custom_fields: CustomFieldPanel;
    invoice: Invoice;
    client: Client;
    lines: InvoiceLine[];
    can_manage: boolean;
}

function voidInvoice(invoice: Invoice) {
    const reason = window.prompt(`Void ${invoice.number}? Give a reason the client will see, or leave it blank.`);
    if (reason !== null) {
        router.post(`/invoices/${invoice.id}/void`, { reason });
    }
}

export default function InvoicesShow({ custom_fields, invoice, client, lines, can_manage }: Props) {
    return (
        <AppLayout title={invoice.number}>
            <PageHeader
                title={invoice.number}
                description={
                    <>
                        <Link href={`/clients/${client.id}/invoices`} className="text-primary hover:underline">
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
                            className="rounded-md border border-input bg-card px-3 py-2 text-sm font-medium text-foreground hover:bg-accent"
                        >
                            {documentLink(invoice).label}
                        </a>
                        {can_manage && invoice.status === 'open' && (
                            <>
                                <Button variant="outline" onClick={() => voidInvoice(invoice)}>
                                    Void
                                </Button>
                                <Button onClick={() => router.post(`/invoices/${invoice.id}/payment`)}>
                                    Mark paid
                                </Button>
                            </>
                        )}
                    </>
                }
            />
            <CustomFieldsPanel panel={custom_fields} className="mb-6" />
            <Panel title="Line items" actions={<StatusBadge invoice={invoice} />}>
                <LinesTable invoice={invoice} lines={lines} />
                {invoice.notes && (
                    <p className="mt-4 text-sm whitespace-pre-line text-muted-foreground">{invoice.notes}</p>
                )}
                {invoice.status === 'void' && (
                    <p className="mt-4 text-sm text-muted-foreground">
                        Voided {invoice.voided_at && formatDate(invoice.voided_at)}
                        {invoice.void_reason && `: ${invoice.void_reason}`}
                    </p>
                )}
            </Panel>
        </AppLayout>
    );
}
