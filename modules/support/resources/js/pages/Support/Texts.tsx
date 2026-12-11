import { Link, router, useForm } from '@inertiajs/react';
import { useEffect, useRef, type FormEvent } from 'react';

import { useLiveHighlight } from '@/lib/live-highlight';
import { Badge, Button, ButtonLink, Field, PageHeader, Panel, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';

import AssignToContact, { type AssignClient } from './AssignToContact';
import { CallBackButton } from './Calls';
import TextBubble, { type ThreadText } from './TextBubble';
import { useCanIntegrations } from '@/components/IntegrationsLink';

interface Contact {
    id: number;
    name: string;
    client_id: number;
}

interface Thread {
    phone: string;
    formatted_phone: string;
    contact: Contact | null;
    last: ThreadText;
    unread: boolean;
    waiting: boolean;
}

interface OpenThread extends Thread {
    client: { id: number; name: string } | null;
    texts: ThreadText[];
    waiting_id: number | null;
    opted_out: boolean;
    textable: boolean;
}

interface Props {
    threads: Thread[];
    thread: OpenThread | null;
    clients: AssignClient[];
    ready: boolean;
    number: string;
    can_set_up: boolean;
    can_call: boolean;
}

export function BlockButton({ phone }: { phone: string }) {
    return (
        <Button
            type="button"
            variant="ghost"
            size="sm"
            className="text-destructive"
            onClick={() => {
                if (window.confirm('Block this number? Its calls are refused and its texts set aside.')) {
                    router.post('/support/blocked-numbers', { phone }, { preserveScroll: true });
                }
            }}
        >
            Block number
        </Button>
    );
}

function threadHref(phone: string) {
    return `/support/texts?number=${encodeURIComponent(phone)}`;
}

function ThreadList({ threads, open }: { threads: Thread[]; open: string | null }) {
    const highlight = useLiveHighlight(threads, (thread) => thread.phone);
    if (threads.length === 0) {
        return <p className="text-sm text-muted-foreground">No texts yet.</p>;
    }

    return (
        <ul className="-mx-2 max-h-[70vh] space-y-1 overflow-y-auto">
            {threads.map((thread) => (
                <li key={thread.phone} className={`rounded-md ${highlight(thread)}`}>
                    <Link
                        href={threadHref(thread.phone)}
                        preserveScroll
                        className={`block rounded-md px-2 py-2 hover:bg-muted ${thread.phone === open ? 'bg-muted' : ''}`}
                    >
                        <span className="flex items-baseline justify-between gap-2">
                            <span
                                className={`truncate text-sm text-foreground ${thread.unread || thread.waiting ? 'font-semibold' : ''}`}
                            >
                                {thread.contact?.name ?? thread.formatted_phone}
                            </span>
                            <span className="shrink-0 text-xs text-muted-foreground">
                                {formatDateTime(thread.last.created_at)}
                            </span>
                        </span>
                        <span className="mt-0.5 flex items-center gap-2">
                            <span className="truncate text-xs text-muted-foreground">
                                {thread.last.direction === 'out' ? 'You: ' : ''}
                                {thread.last.body || '(photo)'}
                            </span>
                            {thread.waiting && <Badge variant="warning">Needs a client</Badge>}
                            {thread.unread && <Badge variant="secondary">New</Badge>}
                        </span>
                    </Link>
                </li>
            ))}
        </ul>
    );
}

function Reply({ thread, ready }: { thread: OpenThread; ready: boolean }) {
    const form = useForm({ body: '' });
    const contact = thread.contact;

    if (!contact) {
        return null;
    }
    if (!ready) {
        return <p className="text-sm text-muted-foreground">Texting is off until Twilio is connected.</p>;
    }
    if (thread.opted_out) {
        return (
            <p className="text-sm text-muted-foreground">
                {contact.name} replied STOP, so they can't be texted until they send START.
            </p>
        );
    }
    if (!thread.textable) {
        return <p className="text-sm text-muted-foreground">{contact.name} has no mobile number on file.</p>;
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((d) => ({ contact_id: contact!.id, body: d.body }));
        form.post('/support/texts', { preserveScroll: true, onSuccess: () => form.setData('body', '') });
    }

    return (
        <form onSubmit={submit} className="space-y-3">
            <Field
                label={`Text ${contact.name}`}
                error={form.errors.body}
                hint="Their reply comes back here. Replies on a ticket text from the ticket instead."
            >
                <Textarea
                    rows={3}
                    maxLength={1400}
                    value={form.data.body}
                    onChange={(e) => form.setData('body', e.target.value)}
                />
            </Field>
            <div className="flex justify-end">
                <Button type="submit" disabled={form.processing || !form.data.body.trim()}>
                    Send text
                </Button>
            </div>
        </form>
    );
}

function Conversation({
    thread,
    clients,
    ready,
    canCall,
}: {
    thread: OpenThread;
    clients: AssignClient[];
    ready: boolean;
    canCall: boolean;
}) {
    const end = useRef<HTMLLIElement>(null);
    const highlight = useLiveHighlight(thread.texts, (text) => text.id);
    useEffect(() => end.current?.scrollIntoView({ block: 'nearest' }), [thread.phone, thread.texts.length]);

    return (
        <Panel
            title={thread.contact?.name ?? thread.formatted_phone}
            description={
                thread.contact
                    ? `${thread.formatted_phone}${thread.client ? `, ${thread.client.name}` : ''}`
                    : 'No contact has this number.'
            }
            actions={
                <div className="flex flex-wrap items-center gap-2">
                    {thread.client && (
                        <ButtonLink href={`/clients/${thread.client.id}`} variant="outline">
                            Client
                        </ButtonLink>
                    )}
                    {canCall && <CallBackButton phone={thread.phone} contactId={thread.contact?.id} />}
                    {!thread.contact && <BlockButton phone={thread.phone} />}
                </div>
            }
        >
            <div className="space-y-6">
                <ul className="max-h-[55vh] space-y-3 overflow-y-auto">
                    {thread.texts.map((text) => (
                        <TextBubble key={text.id} text={text} className={highlight(text)} />
                    ))}
                    <li ref={end} aria-hidden />
                </ul>
                {thread.waiting_id ? (
                    <div className="space-y-3 border-t border-border pt-4">
                        <p className="text-sm text-muted-foreground">
                            Say who sent this and it becomes a ticket, along with any later texts from the number.
                        </p>
                        <AssignToContact action={`/support/texts/${thread.waiting_id}`} clients={clients} />
                    </div>
                ) : (
                    <div className="border-t border-border pt-4">
                        <Reply key={thread.phone} thread={thread} ready={ready} />
                    </div>
                )}
            </div>
        </Panel>
    );
}

export default function Texts({ threads, thread, clients, ready, number, can_set_up, can_call }: Props) {
    const canIntegrations = useCanIntegrations();
    return (
        <AppLayout title="Texts">
            <PageHeader
                title="Texts"
                description={
                    ready
                        ? `Conversations with ${number || 'your Twilio number'}. Texts from known contacts also go on their tickets.`
                        : 'Text messaging is off until a Twilio account is set up.'
                }
                actions={
                    can_set_up &&
                    canIntegrations && (
                        <ButtonLink href="/settings/integrations#twilio" variant="outline">
                            Settings
                        </ButtonLink>
                    )
                }
            />
            <div className="grid gap-6 lg:grid-cols-[20rem_1fr]">
                <Panel title="Conversations">
                    <ThreadList threads={threads} open={thread?.phone ?? null} />
                </Panel>
                {thread && <Conversation thread={thread} clients={clients} ready={ready} canCall={can_call} />}
            </div>
        </AppLayout>
    );
}
