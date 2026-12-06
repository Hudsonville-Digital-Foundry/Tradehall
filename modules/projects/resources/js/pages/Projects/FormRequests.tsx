import { Link } from '@inertiajs/react';

import { Badge } from '@/components/ui';
import { formatDate } from '@/lib/format';

import type { ProjectFormRequest } from './types';

/** The forms sent for a project. hrefOf is where each one opens. */
export default function FormRequests({
    requests,
    hrefOf,
    empty,
}: {
    requests: ProjectFormRequest[];
    hrefOf: (request: ProjectFormRequest) => string;
    empty: string;
}) {
    if (requests.length === 0) {
        return <p className="text-sm text-muted-foreground">{empty}</p>;
    }

    return (
        <ul className="divide-y divide-border">
            {requests.map((request) => (
                <li key={request.id} className="flex flex-wrap items-center justify-between gap-2 py-2 text-sm">
                    <Link href={hrefOf(request)} className="font-medium text-primary hover:underline">
                        {request.title}
                    </Link>
                    <span className="flex items-center gap-2 text-xs text-muted-foreground">
                        {request.status === 'submitted' && request.submitted_at
                            ? `Sent back ${formatDate(request.submitted_at)}`
                            : request.due_on
                              ? `Due ${formatDate(request.due_on)}`
                              : null}
                        <Badge variant={request.status === 'submitted' ? 'success' : 'warning'}>
                            {request.status === 'submitted' ? 'Answered' : 'Waiting'}
                        </Badge>
                    </span>
                </li>
            ))}
        </ul>
    );
}
