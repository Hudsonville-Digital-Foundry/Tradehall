import { formatDateTime } from '@/lib/format';

import type { Reply } from './types';

export default function Thread({ replies }: { replies: Reply[] }) {
    return (
        <ol className="space-y-4">
            {replies.map((reply) => (
                <li
                    key={reply.id}
                    className={`rounded-lg border p-4 ${reply.internal ? 'border-warning/30 bg-warning/10' : reply.user.client_id ? 'border-border bg-card' : 'border-info/20 bg-info/10'}`}
                >
                    <div className="mb-2 flex items-baseline justify-between text-sm">
                        <span className="font-medium">
                            {reply.user.name}
                            {reply.internal && (
                                <span className="ml-2 text-xs font-normal text-primary">Internal note</span>
                            )}
                        </span>
                        <span className="text-xs text-muted-foreground">{formatDateTime(reply.created_at)}</span>
                    </div>
                    <p className="text-sm whitespace-pre-line text-foreground">{reply.body}</p>
                </li>
            ))}
        </ol>
    );
}
