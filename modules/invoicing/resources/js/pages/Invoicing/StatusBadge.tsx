import { Badge } from '@/components/ui';

import { type Invoice, isOverdue, isPartlyPaid } from './types';

export default function StatusBadge({ invoice }: { invoice: Invoice }) {
    if (invoice.status === 'paid') {
        return <Badge tone="good">Paid</Badge>;
    }
    if (invoice.status === 'void') {
        return <Badge>Void</Badge>;
    }

    if (isOverdue(invoice)) {
        return <Badge tone="bad">Overdue</Badge>;
    }

    return isPartlyPaid(invoice) ? <Badge tone="warn">Partly paid</Badge> : <Badge tone="warn">Open</Badge>;
}
