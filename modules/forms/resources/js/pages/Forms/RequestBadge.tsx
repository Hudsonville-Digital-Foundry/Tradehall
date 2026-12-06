import { Badge } from '@/components/ui';

import type { FormRequest } from './types';

export function RequestBadge({ request }: { request: Pick<FormRequest, 'status'> }) {
    return request.status === 'submitted' ? (
        <Badge variant="success">Answered</Badge>
    ) : (
        <Badge variant="warning">Waiting</Badge>
    );
}
