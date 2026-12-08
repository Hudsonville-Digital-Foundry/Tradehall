import { Badge } from '@/components/ui';

import { type Stage, stageLabel } from './types';

export default function StageBadge({ stage }: { stage: Stage }) {
    switch (stage) {
        case 'won':
            return <Badge tone="good">Won</Badge>;
        case 'lost':
            return <Badge tone="bad">Lost</Badge>;
        case 'new':
            return <Badge variant="outline">New</Badge>;
    }

    return <Badge variant="info">{stageLabel(stage)}</Badge>;
}
