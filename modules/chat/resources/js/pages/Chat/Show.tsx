import { Link, router, useForm, usePage } from '@inertiajs/react';
import { Fragment, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react';

import Markdown from '@/components/Markdown';
import { Badge, Button, Card, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { useLiveHighlight } from '@/lib/live-highlight';
import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

import { type Approval, type Message, type Person, PeoplePicker, type ThreadSummary, ThreadList, when } from './parts';

interface Props {
    thread: { id: number; title: string; agent_user_id: number | null; created_by: number | null };
    members: Person[];
    messages: Message[];
    working: string[];
    threads: ThreadSummary[];
    invite: { staff: Person[]; agents: Person[] };
}

export default function ChatShow({ thread, members, messages, working, threads, invite }: Props) {
    const { auth } = usePage<SharedProps>().props;
    const highlight = useLiveHighlight(messages, (message) => message.id);
    const [showPeople, setShowPeople] = useState(false);
    const others = members.filter((member) => member.id !== auth.user?.id);

    // Keep the newest message in view when the thread opens and whenever one arrives.
    const last = messages.at(-1)?.id;
    useLayoutEffect(() => {
        window.scrollTo({ top: document.documentElement.scrollHeight });
    }, [last, working.length]);

    return (
        <AppLayout title={thread.title}>
            <div className="mx-auto grid w-full max-w-6xl gap-6 lg:grid-cols-[18rem_minmax(0,1fr)]">
                <aside className="hidden lg:block">
                    <Card className="sticky top-8 max-h-[calc(100vh-4rem)] overflow-y-auto rounded-lg py-0">
                        <div className="flex items-center justify-between border-b px-4 py-3">
                            <h2 className="text-sm font-semibold text-foreground">Chats</h2>
                            <Link href="/chat" className="text-sm text-primary hover:underline">
                                New
                            </Link>
                        </div>
                        <ThreadList threads={threads} current={thread.id} />
                    </Card>
                </aside>

                <section className="flex min-w-0 flex-col">
                    <header className="mb-4 flex items-start justify-between gap-3">
                        <div className="min-w-0">
                            <h1 className="text-xl font-semibold tracking-tight break-words text-foreground md:text-2xl">
                                {thread.title}
                            </h1>
                            <p className="mt-1 truncate text-sm text-muted-foreground">
                                With {others.map((member) => member.name).join(', ') || 'just you'}
                            </p>
                        </div>
                        <Button variant="outline" size="sm" onClick={() => setShowPeople(!showPeople)}>
                            People ({members.length})
                        </Button>
                    </header>

                    {showPeople && (
                        <People
                            thread={thread}
                            members={members}
                            invite={invite}
                            me={auth.user?.id}
                            onDone={() => setShowPeople(false)}
                        />
                    )}

                    <ol className="flex-1 space-y-3 pb-4" aria-live="polite">
                        {messages.map((message, index) => (
                            <Fragment key={message.id}>
                                {startsDay(messages, index) && (
                                    <li className="py-2 text-center text-xs text-muted-foreground">
                                        {new Date(message.created_at).toLocaleDateString([], {
                                            weekday: 'long',
                                            month: 'long',
                                            day: 'numeric',
                                        })}
                                    </li>
                                )}
                                <MessageItem
                                    message={message}
                                    members={members}
                                    threadId={thread.id}
                                    grouped={sameAuthor(messages, index)}
                                    className={message.mine ? '' : highlight(message)}
                                />
                            </Fragment>
                        ))}
                        {working.map((name) => (
                            <li key={name} className="flex items-center gap-2 text-sm text-muted-foreground">
                                <span className="flex gap-1" aria-hidden>
                                    <Dot delay="0ms" />
                                    <Dot delay="150ms" />
                                    <Dot delay="300ms" />
                                </span>
                                {name} is working…
                            </li>
                        ))}
                    </ol>

                    <Composer threadId={thread.id} members={others} />
                </section>
            </div>
        </AppLayout>
    );
}

function Dot({ delay }: { delay: string }) {
    return (
        <span className="size-1.5 animate-bounce rounded-full bg-muted-foreground" style={{ animationDelay: delay }} />
    );
}

function startsDay(messages: Message[], index: number) {
    if (index === 0) return true;

    return (
        new Date(messages[index - 1].created_at).toDateString() !== new Date(messages[index].created_at).toDateString()
    );
}

function sameAuthor(messages: Message[], index: number) {
    const previous = messages[index - 1];
    const message = messages[index];

    return (
        previous !== undefined &&
        previous.kind === 'message' &&
        message.kind === 'message' &&
        previous.author?.id === message.author?.id &&
        new Date(message.created_at).getTime() - new Date(previous.created_at).getTime() < 5 * 60 * 1000
    );
}

function MessageItem({
    message,
    members,
    threadId,
    grouped,
    className,
}: {
    message: Message;
    members: Person[];
    threadId: number;
    grouped: boolean;
    /** Highlights a message that just arrived. */
    className?: string;
}) {
    if (message.kind === 'notice') {
        return <li className="py-1 text-center text-xs text-muted-foreground">{message.body}</li>;
    }

    if (message.kind === 'approval' && message.approval) {
        return (
            <li className={cn('max-w-xl rounded-lg', className)}>
                <ApprovalCard
                    approval={message.approval}
                    title={message.body}
                    from={message.author}
                    threadId={threadId}
                />
            </li>
        );
    }

    return (
        <li
            className={cn(
                'flex flex-col rounded-2xl',
                message.mine ? 'items-end' : 'items-start',
                grouped && '-mt-2',
                className,
            )}
        >
            {!grouped && (
                <div className="mb-1 flex items-center gap-2 px-1 text-xs text-muted-foreground">
                    {!message.mine && <span className="font-medium text-foreground">{message.author?.name}</span>}
                    {message.author?.is_agent && <Badge variant="info">Agent</Badge>}
                    <time dateTime={message.created_at}>{when(message.created_at)}</time>
                </div>
            )}
            <div
                className={cn(
                    'max-w-[85%] rounded-2xl px-3.5 py-2 text-sm break-words sm:max-w-[75%]',
                    !message.html && 'whitespace-pre-wrap',
                    message.mine ? 'bg-primary text-primary-foreground' : 'bg-muted text-foreground',
                    message.author?.is_agent && 'border border-info/30 bg-info/10',
                )}
            >
                {message.html ? (
                    <Markdown
                        html={withMentions(message.html, members, message.mine)}
                        className={cn(
                            message.mine &&
                                'text-primary-foreground [&_a]:text-primary-foreground [&_blockquote]:text-primary-foreground/80 [&_code]:bg-primary-foreground/15 [&_pre]:bg-primary-foreground/15',
                        )}
                    />
                ) : (
                    <WithMentions text={message.body} members={members} mine={message.mine} />
                )}
            </div>
        </li>
    );
}

/** Highlights @mentions of the thread's members. */
/** Bolds each @mention of a member in server-rendered HTML. Names are escaped the way the server escapes text. */
function withMentions(html: string, members: Person[], mine: boolean) {
    const escape = (text: string) =>
        text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
    const names = members
        .map((member) => escape(member.name))
        .sort((a, b) => b.length - a.length)
        .map((name) => name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
    if (names.length === 0) return html;

    // Only text between tags, so a name inside a link's address is left alone.
    const pattern = new RegExp(`(@(?:${names.join('|')}))(?![\\p{L}\\p{N}])`, 'giu');
    const style = mine ? 'font-semibold' : 'font-semibold text-primary';

    return html.replace(
        />([^<]+)</g,
        (_, text: string) => `>${text.replace(pattern, `<span class="${style}">$1</span>`)}<`,
    );
}

function WithMentions({ text, members, mine }: { text: string; members: Person[]; mine: boolean }) {
    const pattern = useMemo(() => {
        const names = members
            .map((member) => member.name)
            .sort((a, b) => b.length - a.length)
            .map((name) => name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));

        return names.length ? new RegExp(`(@(?:${names.join('|')}))(?![\\p{L}\\p{N}])`, 'giu') : null;
    }, [members]);

    if (!pattern) return <>{text}</>;

    const parts: ReactNode[] = text.split(pattern).map((part, index) =>
        index % 2 === 1 ? (
            <span key={index} className={cn('font-semibold', !mine && 'text-primary')}>
                {part}
            </span>
        ) : (
            part
        ),
    );

    return <>{parts}</>;
}

const statusText = {
    pending: 'Waiting for approval',
    done: 'Approved',
    rejected: 'Declined',
    failed: 'Approved, but it failed',
} as const;

const statusTone = { pending: 'warning', done: 'success', rejected: 'secondary', failed: 'destructive' } as const;

function ApprovalCard({
    approval,
    title,
    from,
    threadId,
}: {
    approval: Approval;
    title: string;
    from: Person | null;
    threadId: number;
}) {
    const [sending, setSending] = useState(false);
    const decide = (approve: boolean) =>
        router.post(
            `/chat/${threadId}/approvals/${approval.id}`,
            { approve },
            { preserveScroll: true, onStart: () => setSending(true), onFinish: () => setSending(false) },
        );

    return (
        <Card className="gap-3 rounded-lg border-warning/40 px-4 py-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="text-sm">
                    <span className="font-medium text-foreground">{from?.name ?? 'An agent'}</span>
                    <span className="text-muted-foreground"> wants to: </span>
                    <span className="font-medium text-foreground">{title}</span>
                </div>
                <Badge variant={statusTone[approval.status]}>
                    {statusText[approval.status]}
                    {approval.decided_by && approval.status !== 'pending' && ` by ${approval.decided_by}`}
                </Badge>
            </div>
            <Arguments values={approval.arguments} />
            {approval.status === 'pending' &&
                (approval.can_decide ? (
                    <div className="flex gap-2">
                        <Button size="sm" disabled={sending} onClick={() => decide(true)}>
                            Approve
                        </Button>
                        <Button size="sm" variant="outline" disabled={sending} onClick={() => decide(false)}>
                            Decline
                        </Button>
                    </div>
                ) : (
                    <p className="text-xs text-muted-foreground">
                        Someone who can do this themselves, or who sets up agents, needs to approve it.
                    </p>
                ))}
            {approval.status === 'failed' && approval.result != null && (
                <pre className="overflow-x-auto rounded bg-muted p-2 text-xs whitespace-pre-wrap text-destructive">
                    {JSON.stringify(approval.result, null, 2)}
                </pre>
            )}
        </Card>
    );
}

function Arguments({ values }: { values: Record<string, unknown> }) {
    const entries = Object.entries(values ?? {});
    if (entries.length === 0) return null;

    return (
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 rounded-md bg-muted/60 px-3 py-2 text-xs">
            {entries.map(([key, value]) => (
                <Fragment key={key}>
                    <dt className="text-muted-foreground">{key.replaceAll('_', ' ')}</dt>
                    <dd className="break-words whitespace-pre-wrap text-foreground">
                        {typeof value === 'string' ? value : JSON.stringify(value)}
                    </dd>
                </Fragment>
            ))}
        </dl>
    );
}

function Composer({ threadId, members }: { threadId: number; members: Person[] }) {
    const form = useForm({ body: '' });
    const input = useRef<HTMLTextAreaElement>(null);
    const [query, setQuery] = useState<string | null>(null);

    const suggestions =
        query === null ? [] : members.filter((member) => member.name.toLowerCase().startsWith(query.toLowerCase()));

    // Grow with the text, up to about eight lines.
    useEffect(() => {
        const box = input.current;
        if (!box) return;
        box.style.height = 'auto';
        box.style.height = `${Math.min(box.scrollHeight, 200)}px`;
    }, [form.data.body]);

    const track = (value: string, caret: number) => {
        const match = /(?:^|\s)@([^@\n]{0,30})$/.exec(value.slice(0, caret));
        setQuery(match ? match[1] : null);
    };

    const mention = (person: Person) => {
        const box = input.current;
        const caret = box?.selectionStart ?? form.data.body.length;
        const before = form.data.body.slice(0, caret).replace(/@([^@\n]{0,30})$/, `@${person.name} `);
        form.setData('body', before + form.data.body.slice(caret));
        setQuery(null);
        requestAnimationFrame(() => {
            box?.focus();
            box?.setSelectionRange(before.length, before.length);
        });
    };

    const send = () => {
        if (!form.data.body.trim() || form.processing) return;
        form.post(`/chat/${threadId}/messages`, {
            preserveScroll: true,
            onSuccess: () => form.reset(),
        });
    };

    return (
        <div className="sticky bottom-[calc(3.75rem+env(safe-area-inset-bottom))] -mx-4 border-t bg-background/95 px-4 py-3 backdrop-blur md:bottom-0 md:-mx-0 md:rounded-lg md:border md:px-3">
            {suggestions.length > 0 && (
                <ul
                    className="mb-2 overflow-hidden rounded-md border bg-card shadow-sm"
                    role="listbox"
                    aria-label="Mention"
                >
                    {suggestions.map((person) => (
                        <li key={person.id}>
                            <button
                                type="button"
                                className="flex w-full items-center gap-2 px-3 py-2 text-left text-sm hover:bg-muted"
                                onMouseDown={(event) => {
                                    event.preventDefault();
                                    mention(person);
                                }}
                            >
                                <span className="flex-1 text-foreground">{person.name}</span>
                                {person.is_agent && <Badge variant="info">Agent</Badge>}
                            </button>
                        </li>
                    ))}
                </ul>
            )}
            <form
                className="flex items-end gap-2"
                onSubmit={(event) => {
                    event.preventDefault();
                    send();
                }}
            >
                <Textarea
                    ref={input}
                    rows={1}
                    value={form.data.body}
                    aria-label="Message"
                    placeholder="Message (@ to mention)"
                    className="max-h-[200px] min-h-10 resize-none"
                    onChange={(event) => {
                        form.setData('body', event.target.value);
                        track(event.target.value, event.target.selectionStart);
                    }}
                    onKeyDown={(event) => {
                        if (event.key === 'Escape') setQuery(null);
                        if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
                            event.preventDefault();
                            if (suggestions.length > 0) mention(suggestions[0]);
                            else send();
                        }
                    }}
                />
                <Button type="submit" disabled={form.processing || !form.data.body.trim()}>
                    Send
                </Button>
            </form>
            {form.errors.body && <p className="mt-1 text-sm text-destructive">{form.errors.body}</p>}
        </div>
    );
}

function People({
    thread,
    members,
    invite,
    me,
    onDone,
}: {
    thread: Props['thread'];
    members: Person[];
    invite: Props['invite'];
    me?: number;
    onDone: () => void;
}) {
    const [chosen, setChosen] = useState<number[]>([]);
    const candidates = [...invite.agents, ...invite.staff];
    const starter = thread.created_by === me;

    const add = () =>
        router.post(
            `/chat/${thread.id}/members`,
            { user_ids: chosen },
            { preserveScroll: true, onSuccess: () => setChosen([]) },
        );
    const remove = (person: Person) =>
        router.delete(`/chat/${thread.id}/members/${person.id}`, { preserveScroll: true });

    return (
        <Card className="mb-4 gap-4 rounded-lg px-4 py-4">
            <div>
                <h2 className="mb-2 text-sm font-semibold text-foreground">In this chat</h2>
                <ul className="divide-y divide-border">
                    {members.map((member) => (
                        <li key={member.id} className="flex items-center gap-2 py-2 text-sm">
                            <span className="flex-1 text-foreground">
                                {member.name}
                                {member.id === me && <span className="text-muted-foreground"> (you)</span>}
                            </span>
                            {member.is_agent && <Badge variant="info">Agent</Badge>}
                            {(member.id === me || member.is_agent || starter) && (
                                <Button variant="ghost" size="sm" onClick={() => remove(member)}>
                                    {member.id === me ? 'Leave' : 'Remove'}
                                </Button>
                            )}
                        </li>
                    ))}
                </ul>
            </div>
            {candidates.length > 0 && (
                <div>
                    <h2 className="mb-2 text-sm font-semibold text-foreground">Add people or agents</h2>
                    <PeoplePicker people={candidates} chosen={chosen} onChange={setChosen} />
                    <div className="mt-3 flex gap-2">
                        <Button size="sm" disabled={chosen.length === 0} onClick={add}>
                            Add
                        </Button>
                        <Button size="sm" variant="outline" onClick={onDone}>
                            Done
                        </Button>
                    </div>
                </div>
            )}
        </Card>
    );
}
