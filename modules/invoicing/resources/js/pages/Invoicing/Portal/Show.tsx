import { PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import LinesTable from '../LinesTable';
import StatusBadge from '../StatusBadge';
import type { Invoice, InvoiceLine } from '../types';

export default function PortalInvoice({ invoice, lines }: { invoice: Invoice; lines: InvoiceLine[] }) {
    return (
        <AppLayout title={invoice.number}>
            <PageHeader
                title={invoice.number}
                description={`Issued ${formatDate(invoice.issued_on)} · Due ${formatDate(invoice.due_on)}`}
            />
            <Panel title="Line items" actions={<StatusBadge invoice={invoice} />}>
                <LinesTable invoice={invoice} lines={lines} />
                {invoice.notes && <p className="mt-4 text-sm whitespace-pre-line text-stone-600">{invoice.notes}</p>}
            </Panel>
        </AppLayout>
    );
}
