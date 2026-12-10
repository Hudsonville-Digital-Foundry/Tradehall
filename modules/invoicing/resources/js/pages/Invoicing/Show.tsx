import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import Markdown from '@/components/Markdown';
import { type CustomFieldPanel, CustomFieldsPanel } from '@/components/CustomFields';
import EmailActivityPanel from '@/components/EmailActivity';
import { Button, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { Client, EmailActivity } from '@/types';

import LinesTable from './LinesTable';
import Payments from './Payments';
import RecordPayment from './RecordPayment';
import StatusBadge from './StatusBadge';
import { documentLink, type Invoice, type InvoiceLine, isPartlyPaid, type Payment } from './types';

interface Props {
    custom_fields: CustomFieldPanel;
    emails: EmailActivity;
    invoice: Invoice;
    /** The invoice's notes, rendered from Markdown. */
    notes_html: string;
    client: Client;
    lines: InvoiceLine[];
    payments: Payment[];
    balance: string;
    today: string;
    can_manage: boolean;
}

function voidInvoice(invoice: Invoice) {
    const reason = window.prompt(`Void ${invoice.number}? Give a reason the client will see, or leave it blank.`);
    if (reason !== null) {
        router.post(`/invoices/${invoice.id}/void`, { reason });
    }
}

export default function InvoicesShow({
    custom_fields,
    emails,
    invoice,
    notes_html,
    client,
    lines,
    payments,
    balance,
    today,
    can_manage,
}: Props) {
    const [recording, setRecording] = useState(false);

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
                                <Button onClick={() => setRecording(true)}>Record payment</Button>
                            </>
                        )}
                    </>
                }
            />
            <CustomFieldsPanel panel={custom_fields} className="mb-6" />
            <EmailActivityPanel activity={emails} className="mb-6" />
            <Panel title="Line items" actions={<StatusBadge invoice={invoice} />}>
                <LinesTable
                    invoice={invoice}
                    lines={lines}
                    paid={isPartlyPaid(invoice) ? { amount: invoice.amount_paid, balance } : undefined}
                />
                {notes_html && <Markdown html={notes_html} className="mt-4 text-muted-foreground" />}
                {invoice.status === 'void' && (
                    <p className="mt-4 text-sm text-muted-foreground">
                        Voided {invoice.voided_at && formatDate(invoice.voided_at)}
                        {invoice.void_reason && `: ${invoice.void_reason}`}
                    </p>
                )}
            </Panel>
            <Payments payments={payments} balance={balance} open={invoice.status === 'open'} />
            {can_manage && invoice.status === 'open' && (
                <RecordPayment
                    invoice={invoice}
                    balance={balance}
                    today={today}
                    open={recording}
                    onClose={() => setRecording(false)}
                />
            )}
        </AppLayout>
    );
}
