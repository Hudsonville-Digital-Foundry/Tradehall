import { Badge } from '@/components/ui';

import { type Quote, isExpired } from './types';

export default function QuoteBadge({ quote, today }: { quote: Quote; today: string }) {
    switch (quote.status) {
        case 'accepted':
            return <Badge tone="good">Accepted</Badge>;
        case 'declined':
            return <Badge tone="bad">Declined</Badge>;
        case 'withdrawn':
            return <Badge>Withdrawn</Badge>;
    }

    return isExpired(quote, today) ? <Badge>Expired</Badge> : <Badge tone="warn">Waiting</Badge>;
}
