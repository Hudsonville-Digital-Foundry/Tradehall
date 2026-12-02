import { Badge } from '@/components/ui';

import { type Invoice, isOverdue } from './types';

export default function StatusBadge({ invoice }: { invoice: Invoice }) {
    if (invoice.status === 'paid') {
        return <Badge tone="good">Paid</Badge>;
    }

    return isOverdue(invoice) ? <Badge tone="bad">Overdue</Badge> : <Badge tone="warn">Open</Badge>;
}
