import { Badge } from '@/components/ui';

import type { Milestone, Project } from './types';

export function ProjectBadge({ project }: { project: Project }) {
    return project.status === 'completed' ? <Badge tone="good">Completed</Badge> : <Badge tone="warn">Active</Badge>;
}

export function MilestoneBadge({ milestone }: { milestone: Milestone }) {
    if (milestone.paid_at) {
        return <Badge tone="good">Paid</Badge>;
    }

    if (milestone.billable_item_id) {
        return <Badge tone="warn">Billed</Badge>;
    }

    return milestone.completed_at ? <Badge tone="good">Done</Badge> : <Badge>Upcoming</Badge>;
}
