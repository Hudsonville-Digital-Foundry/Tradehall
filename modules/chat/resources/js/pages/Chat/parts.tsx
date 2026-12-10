import { Link, router } from '@inertiajs/react';
import { useEffect, useRef } from 'react';

import { Badge, Checkbox } from '@/components/ui';
import { cn } from '@/lib/utils';

export interface Person {
    id: number;
    name: string;
    is_agent: boolean;
}

export interface ThreadSummary {
    id: number;
    title: string;
    with_agent: boolean;
    preview: string;
    last_message_at: string | null;
    unread: boolean;
}

export interface Approval {
    id: number;
    tool: string;
    arguments: Record<string, unknown>;
    status: 'pending' | 'done' | 'rejected' | 'failed';
    result: unknown;
    decided_by: string | null;
    can_decide: boolean;
}

export interface Message {
    id: number;
    kind: 'message' | 'notice' | 'approval';
    body: string;
    /** A message someone wrote, rendered from Markdown. */
    html: string | null;
    author: Person | null;
    mine: boolean;
    created_at: string;
    approval: Approval | null;
}

/** A short time: the clock for today, the date before that. */
export function when(value: string | null): string {
    if (!value) return '';
    const date = new Date(value);
    const today = new Date();

    return date.toDateString() === today.toDateString()
        ? date.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })
        : date.toLocaleDateString([], { month: 'short', day: 'numeric' });
}

export function ThreadList({ threads, current }: { threads: ThreadSummary[]; current?: number }) {
    if (threads.length === 0) {
        return <p className="px-4 py-6 text-center text-sm text-muted-foreground">No chats yet.</p>;
    }

    return (
        <ul className="divide-y divide-border">
            {threads.map((thread) => (
                <li key={thread.id}>
                    <Link
                        href={`/chat/${thread.id}`}
                        aria-current={thread.id === current ? 'page' : undefined}
                        className={cn(
                            'block px-4 py-3 transition-colors hover:bg-muted/60',
                            thread.id === current && 'bg-muted',
                        )}
                    >
                        <div className="flex items-center gap-2">
                            {thread.unread && (
                                <span className="size-2 shrink-0 rounded-full bg-primary" aria-label="Unread" />
                            )}
                            <span
                                className={cn(
                                    'min-w-0 flex-1 truncate text-sm text-foreground',
                                    thread.unread && 'font-semibold',
                                )}
                            >
                                {thread.title}
                            </span>
                            {thread.with_agent && <Badge variant="info">Agent</Badge>}
                            <span className="shrink-0 text-xs text-muted-foreground">
                                {when(thread.last_message_at)}
                            </span>
                        </div>
                        {thread.preview && (
                            <p className="mt-0.5 truncate text-xs text-muted-foreground">{thread.preview}</p>
                        )}
                    </Link>
                </li>
            ))}
        </ul>
    );
}

export function PeoplePicker({
    people,
    chosen,
    onChange,
}: {
    people: Person[];
    chosen: number[];
    onChange: (ids: number[]) => void;
}) {
    if (people.length === 0) {
        return <p className="text-sm text-muted-foreground">No one else can join.</p>;
    }

    return (
        <ul className="max-h-56 space-y-1 overflow-y-auto">
            {people.map((person) => (
                <li key={person.id}>
                    <label className="flex cursor-pointer items-center gap-3 rounded-md px-2 py-2 text-sm hover:bg-muted/60">
                        <Checkbox
                            checked={chosen.includes(person.id)}
                            onChange={(event) =>
                                onChange(
                                    event.target.checked
                                        ? [...chosen, person.id]
                                        : chosen.filter((id) => id !== person.id),
                                )
                            }
                        />
                        <span className="flex-1 text-foreground">{person.name}</span>
                        {person.is_agent && <Badge variant="info">Agent</Badge>}
                    </label>
                </li>
            ))}
        </ul>
    );
}

const live = ['thread', 'members', 'messages', 'working', 'threads', 'invite'];

/**
 * Reloads the thread when the server says it changed. The server streams events while the page is
 * open and ends each stream after a few minutes, so a new one opens. A slow poll covers browsers or
 * proxies that drop the stream. Both stop while the tab is hidden, so a forgotten tab doesn't keep a
 * server that sleeps when idle (such as a demo) awake, and catch up when it's shown again.
 */
export function useThreadUpdates(threadId: number) {
    const source = useRef<EventSource | null>(null);

    useEffect(() => {
        let closed = false;
        let retry: ReturnType<typeof setTimeout> | undefined;
        let poll: ReturnType<typeof setInterval> | undefined;

        const reload = () => router.reload({ only: live });
        const open = () => {
            if (closed || document.hidden || typeof EventSource === 'undefined') return;
            const stream = new EventSource(`/chat/${threadId}/updates`);
            source.current = stream;
            stream.addEventListener('update', (event) => {
                if ((event as MessageEvent).data === '</stream>') {
                    stream.close();
                    retry = setTimeout(open, 1000);

                    return;
                }
                reload();
            });
        };
        const stop = () => {
            clearTimeout(retry);
            clearInterval(poll);
            source.current?.close();
            source.current = null;
        };
        const start = () => {
            open();
            poll = setInterval(reload, 30000);
        };
        const visibility = () => {
            stop();
            if (!document.hidden) {
                reload();
                start();
            }
        };

        if (!document.hidden) start();
        document.addEventListener('visibilitychange', visibility);

        return () => {
            closed = true;
            document.removeEventListener('visibilitychange', visibility);
            stop();
        };
    }, [threadId]);
}
