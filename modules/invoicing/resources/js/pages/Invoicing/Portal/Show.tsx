import { router } from '@inertiajs/react';

import Markdown from '@/components/Markdown';
import { type CustomFieldPanel, PortalCustomFields } from '@/components/CustomFields';
import { Button, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import LinesTable from '../LinesTable';
import Payments from '../Payments';
import StatusBadge from '../StatusBadge';
import { documentLink, type Invoice, type InvoiceLine, isPartlyPaid, type Payment } from '../types';

interface Action {
    label: string;
    href: string;
}

export default function PortalInvoice({
    invoice,
    notes_html,
    lines,
    payments,
    balance,
    actions,
    custom_fields,
}: {
    invoice: Invoice;
    notes_html: string;
    lines: InvoiceLine[];
    payments: Payment[];
    balance: string;
    actions: Action[];
    custom_fields?: CustomFieldPanel;
}) {
    return (
        <AppLayout title={invoice.number}>
            <PageHeader
                title={invoice.number}
                description={`Issued ${formatDate(invoice.issued_on)} · Due ${formatDate(invoice.due_on)}`}
                actions={
                    <>
                        {actions.map((action) => (
                            <Button key={action.href} onClick={() => router.post(action.href)}>
                                {action.label}
                            </Button>
                        ))}
                        <a
                            href={documentLink(invoice).href}
                            target="_blank"
                            rel="noreferrer"
                            className="rounded-md border border-input bg-card px-3 py-2 text-sm font-medium text-foreground hover:bg-accent"
                        >
                            {documentLink(invoice).label}
                        </a>
                    </>
                }
            />
            <PortalCustomFields panel={custom_fields} className="mb-6" />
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
        </AppLayout>
    );
}
