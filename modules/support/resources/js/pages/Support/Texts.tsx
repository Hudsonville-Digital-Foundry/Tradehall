import { Link, router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Badge, Button, ButtonLink, Cell, Field, Input, PageHeader, Panel, Select, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';

type Outcome = '' | 'opened' | 'replied' | 'ignored' | 'rejected' | 'triage';
type Status = 'received' | 'queued' | 'sent' | 'delivered' | 'failed' | 'undelivered';

interface Text {
    id: number;
    direction: 'in' | 'out';
    phone: string;
    formatted_phone: string;
    body: string;
    media_count: number;
    status: Status;
    outcome: Outcome;
    detail: string;
    ticket_id: number | null;
    created_at: string;
    contact?: { id: number; name: string } | null;
    user?: { id: number; name: string } | null;
}

interface Contact {
    id: number;
    name: string;
    phone: string | null;
}

interface Client {
    id: number;
    name: string;
    contacts: Contact[];
}

interface Props {
    waiting: Text[];
    texts: Text[];
    clients: Client[];
    ready: boolean;
    number: string;
    can_set_up: boolean;
}

const outcomes: Record<
    Exclude<Outcome, ''>,
    { label: string; variant: 'success' | 'secondary' | 'destructive' | 'warning' }
> = {
    opened: { label: 'New ticket', variant: 'success' },
    replied: { label: 'Reply', variant: 'success' },
    ignored: { label: 'Ignored', variant: 'secondary' },
    rejected: { label: 'Turned away', variant: 'destructive' },
    triage: { label: 'Needs a client', variant: 'warning' },
};

const statuses: Record<Status, { label: string; variant: 'success' | 'secondary' | 'destructive' }> = {
    received: { label: 'Received', variant: 'secondary' },
    queued: { label: 'Sending', variant: 'secondary' },
    sent: { label: 'Sent', variant: 'secondary' },
    delivered: { label: 'Delivered', variant: 'success' },
    failed: { label: 'Not sent', variant: 'destructive' },
    undelivered: { label: 'Not delivered', variant: 'destructive' },
};

function Assign({ text, clients }: { text: Text; clients: Client[] }) {
    const form = useForm({ client_id: '', contact_id: '', name: '' });
    const { data, setData, errors, processing } = form;
    const client = clients.find((c) => String(c.id) === data.client_id);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((d) =>
            d.contact_id === 'new' || d.contact_id === ''
                ? { client_id: d.client_id ? Number(d.client_id) : null, name: d.name }
                : { contact_id: Number(d.contact_id) },
        );
        form.post(`/support/texts/${text.id}/assignment`, { preserveScroll: true });
    }

    return (
        <form onSubmit={submit} className="grid gap-3 sm:grid-cols-3 sm:items-start">
            <Field label="Client" error={errors.client_id}>
                <Select
                    value={data.client_id}
                    onChange={(e) => {
                        setData((d) => ({ ...d, client_id: e.target.value, contact_id: '' }));
                    }}
                >
                    <option value="">Choose a client</option>
                    {clients.map((c) => (
                        <option key={c.id} value={c.id}>
                            {c.name}
                        </option>
                    ))}
                </Select>
            </Field>
            <Field label="Who sent it" error={errors.contact_id}>
                <Select
                    value={data.contact_id}
                    disabled={!client}
                    onChange={(e) => setData('contact_id', e.target.value)}
                >
                    <option value="">A new contact</option>
                    {client?.contacts.map((c) => (
                        <option key={c.id} value={c.id}>
                            {c.name}
                            {c.phone ? ` (has ${c.phone})` : ''}
                        </option>
                    ))}
                </Select>
            </Field>
            {data.contact_id === '' ? (
                <Field label="Their name" error={errors.name}>
                    <Input
                        value={data.name}
                        onChange={(e) => setData('name', e.target.value)}
                        placeholder="Jake Smith"
                    />
                </Field>
            ) : (
                <p className="text-xs text-muted-foreground sm:field-offset">
                    The number is saved on the contact unless they already have one.
                </p>
            )}
            <div className="flex gap-2 sm:col-span-3 sm:justify-end">
                <Button
                    type="button"
                    variant="ghost"
                    disabled={processing}
                    onClick={() => router.post(`/support/texts/${text.id}/dismissal`, {}, { preserveScroll: true })}
                >
                    Dismiss
                </Button>
                <Button type="submit" disabled={processing || !data.client_id}>
                    Open ticket
                </Button>
            </div>
        </form>
    );
}

function who(text: Text) {
    if (text.direction === 'out') {
        return text.user
            ? `${text.user.name} to ${text.formatted_phone}`
            : `Automatic reply to ${text.formatted_phone}`;
    }
    return text.contact ? `${text.contact.name}, ${text.formatted_phone}` : text.formatted_phone;
}

export default function Texts({ waiting, texts, clients, ready, number, can_set_up }: Props) {
    return (
        <AppLayout title="Texts">
            <PageHeader
                title="Texts"
                description={
                    ready
                        ? `Texts to and from ${number || 'your Twilio number'}. Texts from known contacts go straight to tickets.`
                        : 'Text messaging is off until a Twilio account is set up.'
                }
                actions={
                    can_set_up && (
                        <ButtonLink href="/settings/integrations#twilio" variant="outline">
                            Settings
                        </ButtonLink>
                    )
                }
            />
            <div className="space-y-6">
                {waiting.length > 0 && (
                    <Panel
                        title="Needs a client"
                        description="These came from numbers no contact has. Say who sent each one and it becomes a ticket, along with any later texts from the same number."
                    >
                        <ul className="divide-y divide-border">
                            {waiting.map((text) => (
                                <li key={text.id} className="space-y-3 py-4 first:pt-0 last:pb-0">
                                    <div className="flex flex-wrap items-baseline justify-between gap-2">
                                        <span className="font-medium text-foreground">{text.formatted_phone}</span>
                                        <span className="text-xs text-muted-foreground">
                                            {formatDateTime(text.created_at)}
                                        </span>
                                    </div>
                                    <p className="text-sm whitespace-pre-wrap text-foreground">
                                        {text.body || '(no text)'}
                                        {text.media_count > 0 && (
                                            <span className="ml-1 text-muted-foreground">
                                                + {text.media_count} photo{text.media_count === 1 ? '' : 's'}
                                            </span>
                                        )}
                                    </p>
                                    {text.detail && <p className="text-xs text-muted-foreground">{text.detail}</p>}
                                    <Assign text={text} clients={clients} />
                                </li>
                            ))}
                        </ul>
                    </Panel>
                )}
                <Panel title="Recent texts">
                    <Table headers={['Who', 'Text', 'Result', 'When']} hideOnPhones={[3, 4]} empty="No texts yet.">
                        {texts.map((text) => (
                            <tr key={text.id}>
                                <Cell>
                                    <span className="block text-xs text-muted-foreground">
                                        {text.direction === 'in' ? 'From' : 'To'}
                                    </span>
                                    <span className="text-foreground">{who(text)}</span>
                                </Cell>
                                <Cell>
                                    <span className="line-clamp-3 whitespace-pre-wrap">{text.body || '(photo)'}</span>
                                </Cell>
                                <Cell>
                                    {text.direction === 'in' && text.outcome ? (
                                        <Badge variant={outcomes[text.outcome].variant}>
                                            {outcomes[text.outcome].label}
                                        </Badge>
                                    ) : (
                                        <Badge variant={statuses[text.status].variant}>
                                            {statuses[text.status].label}
                                        </Badge>
                                    )}
                                    {text.ticket_id && (
                                        <Link
                                            href={`/tickets/${text.ticket_id}`}
                                            className="ml-2 text-sm text-muted-foreground underline"
                                        >
                                            #{text.ticket_id}
                                        </Link>
                                    )}
                                    {text.detail && (
                                        <span className="mt-1 block text-xs text-muted-foreground">{text.detail}</span>
                                    )}
                                </Cell>
                                <Cell className="whitespace-nowrap">{formatDateTime(text.created_at)}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
            </div>
        </AppLayout>
    );
}
