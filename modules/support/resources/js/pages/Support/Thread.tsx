import { formatDateTime } from '@/lib/format';

import type { Reply } from './types';

export default function Thread({ replies }: { replies: Reply[] }) {
    return (
        <ol className="space-y-4">
            {replies.map((reply) => (
                <li
                    key={reply.id}
                    className={`rounded-lg border p-4 ${reply.internal ? 'border-amber-200 bg-amber-50' : reply.user.client_id ? 'border-stone-200 bg-white' : 'border-sky-100 bg-sky-50'}`}
                >
                    <div className="mb-2 flex items-baseline justify-between text-sm">
                        <span className="font-medium">
                            {reply.user.name}
                            {reply.internal && (
                                <span className="ml-2 text-xs font-normal text-amber-800">Internal note</span>
                            )}
                        </span>
                        <span className="text-xs text-stone-500">{formatDateTime(reply.created_at)}</span>
                    </div>
                    <p className="text-sm whitespace-pre-line text-stone-800">{reply.body}</p>
                </li>
            ))}
        </ol>
    );
}
