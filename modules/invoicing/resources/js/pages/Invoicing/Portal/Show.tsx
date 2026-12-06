import { router } from '@inertiajs/react';

import { Button, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import LinesTable from '../LinesTable';
import StatusBadge from '../StatusBadge';
import { documentLink, type Invoice, type InvoiceLine } from '../types';

interface Action {
    label: string;
    href: string;
}

export default function PortalInvoice({
    invoice,
    lines,
    actions,
}: {
    invoice: Invoice;
    lines: InvoiceLine[];
    actions: Action[];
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
                            className="rounded-md border border-stone-300 bg-white px-3 py-2 text-sm font-medium text-stone-700 hover:bg-stone-50"
                        >
                            {documentLink(invoice).label}
                        </a>
                    </>
                }
            />
            <Panel title="Line items" actions={<StatusBadge invoice={invoice} />}>
                <LinesTable invoice={invoice} lines={lines} />
                {invoice.notes && <p className="mt-4 text-sm whitespace-pre-line text-stone-600">{invoice.notes}</p>}
                {invoice.status === 'void' && (
                    <p className="mt-4 text-sm text-stone-600">
                        Voided {invoice.voided_at && formatDate(invoice.voided_at)}
                        {invoice.void_reason && `: ${invoice.void_reason}`}
                    </p>
                )}
            </Panel>
        </AppLayout>
    );
}
