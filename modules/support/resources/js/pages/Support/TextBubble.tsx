import { Link, router } from '@inertiajs/react';

import { formatDateTime } from '@/lib/format';

export interface ThreadText {
    id: number;
    direction: 'in' | 'out';
    formatted_phone: string;
    body: string;
    media_count: number;
    status: string;
    outcome: string;
    detail: string;
    ticket_id: number | null;
    created_at: string;
    contact?: { id: number; name: string; client_id: number } | null;
    user?: { id: number; name: string } | null;
}

const failed = ['failed', 'undelivered'];

/** One text in a conversation. Make a ticket shows on replies that are not on one yet. */
export default function TextBubble({
    text,
    clientId,
    className = '',
}: {
    text: ThreadText;
    clientId?: number;
    className?: string;
}) {
    const ticketClient = clientId ?? text.contact?.client_id;
    const out = text.direction === 'out';
    const author = out ? (text.user?.name ?? 'Automatic') : (text.contact?.name ?? text.formatted_phone);

    return (
        <li className={`flex rounded-lg ${out ? 'justify-end' : 'justify-start'} ${className}`}>
            <div className="max-w-[85%] space-y-1 sm:max-w-[70%]">
                <div
                    className={`rounded-lg px-3 py-2 text-sm whitespace-pre-wrap ${
                        out ? 'bg-primary text-primary-foreground' : 'bg-muted text-foreground'
                    }`}
                >
                    {text.body || '(photo)'}
                    {text.media_count > 0 && text.body && (
                        <span className="block text-xs opacity-80">
                            + {text.media_count} photo{text.media_count === 1 ? '' : 's'}
                        </span>
                    )}
                </div>
                <p className={`text-xs text-muted-foreground ${out ? 'text-right' : ''}`}>
                    {author}, {formatDateTime(text.created_at)}
                    {out && failed.includes(text.status) && (
                        <span className="ml-1 text-destructive">Not delivered</span>
                    )}
                    {text.ticket_id && (
                        <Link href={`/tickets/${text.ticket_id}`} className="ml-1 underline">
                            #{text.ticket_id}
                        </Link>
                    )}
                    {!out && text.outcome === 'conversation' && ticketClient && (
                        <button
                            type="button"
                            className="ml-2 text-primary underline"
                            onClick={() =>
                                router.post(
                                    `/clients/${ticketClient}/texts/${text.id}/ticket`,
                                    {},
                                    { preserveScroll: true },
                                )
                            }
                        >
                            Make a ticket
                        </button>
                    )}
                </p>
                {text.detail &&
                    (out
                        ? failed.includes(text.status)
                        : ['conversation', 'ignored', 'triage'].includes(text.outcome)) && (
                        <p className="text-xs text-muted-foreground">{text.detail}</p>
                    )}
            </div>
        </li>
    );
}
