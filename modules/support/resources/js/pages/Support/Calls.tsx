import { Link, router, useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { Badge, Button, ButtonLink, Cell, Field, Input, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';
import { toast } from '@/lib/toast';

import AssignToContact, { type AssignClient } from './AssignToContact';
import { BlockButton } from './Texts';

type Outcome = '' | 'forwarded' | 'ticket' | 'triage' | 'spam' | 'blocked' | 'ended' | 'dismissed' | 'callback';

interface Line {
    who: 'caller' | 'attendant';
    text: string;
}

interface Call {
    id: number;
    direction: 'in' | 'out';
    phone: string;
    formatted_phone: string;
    caller_name: string;
    business: string;
    subject: string;
    summary: string;
    urgency: string;
    transcript: Line[];
    outcome: Outcome;
    detail: string;
    seconds: number;
    ticket_id: number | null;
    created_at: string;
    contact?: { id: number; name: string } | null;
    user?: { id: number; name: string } | null;
}

interface Block {
    id: number;
    phone: string;
    formatted_phone: string;
    reason: string;
    created_at: string;
}

interface Props {
    waiting: Call[];
    calls: Call[];
    blocked: Block[];
    clients: AssignClient[];
    on: boolean;
    can_call: boolean;
    forward_to: string;
    can_set_up: boolean;
    attendant: string;
    can_forward: boolean;
    forward_note: string;
}

const outcomes: Record<
    Exclude<Outcome, ''>,
    {
        label: string;
        variant: 'success' | 'secondary' | 'destructive' | 'warning';
    }
> = {
    forwarded: { label: 'Rang you', variant: 'success' },
    ticket: { label: 'Ticket', variant: 'success' },
    triage: { label: 'Needs a client', variant: 'warning' },
    spam: { label: 'Spam', variant: 'destructive' },
    blocked: { label: 'Blocked', variant: 'destructive' },
    ended: { label: 'Ended', variant: 'secondary' },
    dismissed: { label: 'Dismissed', variant: 'secondary' },
    callback: { label: 'Callback', variant: 'secondary' },
};

function caller(call: Call) {
    const name = call.contact?.name || call.caller_name;
    const parts = [name, call.business && !call.contact ? call.business : ''].filter(Boolean);

    return parts.length > 0 ? `${parts.join(', ')} (${call.formatted_phone})` : call.formatted_phone;
}

function minutes(seconds: number) {
    if (seconds === 0) return '';
    return seconds < 60 ? `${seconds}s` : `${Math.round(seconds / 60)} min`;
}

export function CallBackButton({ phone, contactId }: { phone: string; contactId?: number | null }) {
    return (
        <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() =>
                router.post(
                    '/support/calls',
                    { phone, contact_id: contactId ?? null },
                    {
                        preserveScroll: true,
                        onError: (errors) =>
                            toast(errors.phone ?? "The call wasn't placed.", {
                                tone: 'error',
                            }),
                    },
                )
            }
        >
            Call back
        </Button>
    );
}

function Transcript({ lines }: { lines: Line[] }) {
    const [open, setOpen] = useState(false);
    if (lines.length === 0) return null;

    return (
        <div>
            <button type="button" className="text-xs text-primary underline" onClick={() => setOpen(!open)}>
                {open ? 'Hide' : 'Show'} what was said
            </button>
            {open && (
                <dl className="mt-2 space-y-1 text-sm">
                    {lines.map((line, i) => (
                        <div key={i} className="flex gap-2">
                            <dt className="w-20 shrink-0 text-muted-foreground">
                                {line.who === 'caller' ? 'Caller' : 'Attendant'}
                            </dt>
                            <dd className="text-foreground">{line.text}</dd>
                        </div>
                    ))}
                </dl>
            )}
        </div>
    );
}

function BlockForm() {
    const form = useForm({ phone: '', reason: '' });
    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/support/blocked-numbers', {
            preserveScroll: true,
            onSuccess: () => form.reset(),
        });
    };

    return (
        <form onSubmit={submit} className="grid gap-3 sm:grid-cols-[12rem_1fr_auto] sm:items-end">
            <Field label="Number" error={form.errors.phone}>
                <Input
                    value={form.data.phone}
                    placeholder="(555) 555-0100"
                    onChange={(e) => form.setData('phone', e.target.value)}
                />
            </Field>
            <Field label="Why" error={form.errors.reason}>
                <Input value={form.data.reason} onChange={(e) => form.setData('reason', e.target.value)} />
            </Field>
            <Button type="submit" variant="outline" disabled={form.processing || !form.data.phone}>
                Block
            </Button>
        </form>
    );
}

export default function Calls({
    waiting,
    calls,
    blocked,
    clients,
    on,
    can_call,
    can_set_up,
    attendant,
    can_forward,
    forward_to,
    forward_note,
}: Props) {
    let description = 'The attendant is off, so calls to the Twilio number go wherever Twilio sends them.';
    if (on) {
        description = can_forward
            ? `${attendant} answers calls and can ring ${forward_to} right now.`
            : `${attendant} answers calls. Ringing you is off right now (${forward_note}), so requests become tickets.`;
    }

    return (
        <AppLayout title="Calls">
            <PageHeader
                title="Calls"
                description={description}
                actions={
                    can_set_up && (
                        <ButtonLink href="/settings/calls" variant="outline">
                            Settings
                        </ButtonLink>
                    )
                }
            />
            <div className="space-y-6">
                {waiting.length > 0 && (
                    <Panel
                        title="Needs a client"
                        description="Requests from numbers no contact has. Say who called and it becomes a ticket, or dismiss it."
                    >
                        <ul className="divide-y divide-border">
                            {waiting.map((call) => (
                                <li key={call.id} className="space-y-3 py-4 first:pt-0 last:pb-0">
                                    <div className="flex flex-wrap items-baseline justify-between gap-2">
                                        <span className="font-medium text-foreground">{caller(call)}</span>
                                        <span className="text-xs text-muted-foreground">
                                            {formatDateTime(call.created_at)}
                                        </span>
                                    </div>
                                    {call.subject && (
                                        <p className="text-sm font-medium text-foreground">{call.subject}</p>
                                    )}
                                    <p className="text-sm whitespace-pre-wrap text-foreground">
                                        {call.summary || '(No summary)'}
                                    </p>
                                    {call.detail && <p className="text-xs text-muted-foreground">{call.detail}</p>}
                                    <Transcript lines={call.transcript} />
                                    <AssignToContact
                                        action={`/support/calls/${call.id}`}
                                        clients={clients}
                                        name={call.caller_name}
                                    />
                                    <div className="flex flex-wrap gap-2">
                                        {can_call && <CallBackButton phone={call.phone} />}
                                        <BlockButton phone={call.phone} />
                                    </div>
                                </li>
                            ))}
                        </ul>
                    </Panel>
                )}
                <Panel title="Recent calls">
                    <Table
                        headers={['Caller', 'What they needed', 'Result', 'When']}
                        hideOnPhones={[4]}
                        empty="No calls yet."
                    >
                        {calls.map((call) => (
                            <tr key={call.id}>
                                <Cell>
                                    <span className="block text-xs text-muted-foreground">
                                        {call.direction === 'in' ? 'From' : `${call.user?.name ?? 'Staff'} called`}
                                    </span>
                                    <span className="text-foreground">{caller(call)}</span>
                                </Cell>
                                <Cell>
                                    <span className="line-clamp-3 whitespace-pre-wrap">
                                        {call.subject || call.summary || (call.direction === 'out' ? 'Callback' : '')}
                                    </span>
                                    <Transcript lines={call.transcript} />
                                </Cell>
                                <Cell>
                                    {call.outcome && (
                                        <Badge variant={outcomes[call.outcome].variant}>
                                            {outcomes[call.outcome].label}
                                        </Badge>
                                    )}
                                    {call.ticket_id && (
                                        <Link
                                            href={`/tickets/${call.ticket_id}`}
                                            className="ml-2 text-sm text-muted-foreground underline"
                                        >
                                            #{call.ticket_id}
                                        </Link>
                                    )}
                                    {call.detail && (
                                        <span className="mt-1 block text-xs text-muted-foreground">{call.detail}</span>
                                    )}
                                    <span className="mt-2 flex flex-wrap gap-2">
                                        {can_call && call.outcome !== 'spam' && call.outcome !== 'blocked' && (
                                            <CallBackButton phone={call.phone} contactId={call.contact?.id} />
                                        )}
                                        {call.direction === 'in' && call.outcome === 'spam' && (
                                            <BlockButton phone={call.phone} />
                                        )}
                                    </span>
                                </Cell>
                                <Cell className="whitespace-nowrap">
                                    {formatDateTime(call.created_at)}
                                    <span className="block text-xs text-muted-foreground">{minutes(call.seconds)}</span>
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
                <Panel
                    title="Blocked numbers"
                    description="Calls from these are refused without answering, and their texts are set aside."
                >
                    <div className="space-y-4">
                        <BlockForm />
                        {blocked.length > 0 && (
                            <ul className="divide-y divide-border">
                                {blocked.map((block) => (
                                    <li key={block.id} className="flex items-center justify-between gap-2 py-2">
                                        <span className="text-sm text-foreground">
                                            {block.formatted_phone}
                                            {block.reason && (
                                                <span className="ml-2 text-muted-foreground">{block.reason}</span>
                                            )}
                                        </span>
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            size="sm"
                                            onClick={() =>
                                                router.delete(`/support/blocked-numbers/${block.id}`, {
                                                    preserveScroll: true,
                                                })
                                            }
                                        >
                                            Unblock
                                        </Button>
                                    </li>
                                ))}
                            </ul>
                        )}
                    </div>
                </Panel>
            </div>
        </AppLayout>
    );
}
