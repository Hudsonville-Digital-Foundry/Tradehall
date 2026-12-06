import { Badge } from '@/components/ui';

import type { Contract } from './types';

export default function StatusBadge({ status }: { status: Contract['status'] }) {
    switch (status) {
        case 'draft':
            return <Badge variant="outline">Draft</Badge>;
        case 'sent':
            return <Badge tone="warn">Awaiting signature</Badge>;
        case 'signed':
            return <Badge tone="good">Signed</Badge>;
        case 'declined':
            return <Badge tone="bad">Declined</Badge>;
        case 'withdrawn':
            return <Badge>Withdrawn</Badge>;
    }
}
