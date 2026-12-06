import { Badge } from '@/components/ui';

import { type Proposal, isExpired } from './types';

export default function StatusBadge({ proposal, today }: { proposal: Proposal; today: string }) {
    switch (proposal.status) {
        case 'draft':
            return <Badge variant="outline">Draft</Badge>;
        case 'accepted':
            return <Badge tone="good">Accepted</Badge>;
        case 'declined':
            return <Badge tone="bad">Declined</Badge>;
        case 'withdrawn':
            return <Badge>Withdrawn</Badge>;
    }

    return isExpired(proposal, today) ? <Badge>Expired</Badge> : <Badge tone="warn">Waiting</Badge>;
}
