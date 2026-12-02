import { Badge } from '@/components/ui';
import { titleCase } from '@/lib/format';

import type { Priority, Status } from './types';

export function StatusBadge({ status, label }: { status: Status; label: string }) {
    const tone = status === 'open' ? 'warn' : status === 'closed' ? 'neutral' : 'good';

    return <Badge tone={tone}>{label}</Badge>;
}

export function PriorityBadge({ priority }: { priority: Priority }) {
    const tone = priority === 'urgent' ? 'bad' : priority === 'high' ? 'warn' : 'neutral';

    return <Badge tone={tone}>{titleCase(priority)}</Badge>;
}
