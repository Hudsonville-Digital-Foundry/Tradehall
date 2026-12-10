import { Link, router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, ButtonLink, Field, Panel, Select, Textarea } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import { formatDateTime } from '@/lib/format';
import type { Client } from '@/types';

import { CallBackButton } from './Calls';

interface Text {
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
    contact?: { id: number; name: string } | null;
    user?: { id: number; name: string } | null;
}

interface Contact {
    id: number;
    name: string;
    phone: string;
    opted_out: boolean;
}

interface Props {
    client: Client;
    texts: Text[];
    contacts: Contact[];
    ready: boolean;
    can_call: boolean;
}

const failed = ['failed', 'undelivered'];

function Bubble({ text, clientId }: { text: Text; clientId: number }) {
    const out = text.direction === 'out';
    const author = out ? (text.user?.name ?? 'Automatic') : (text.contact?.name ?? text.formatted_phone);

    return (
        <li className={`flex ${out ? 'justify-end' : 'justify-start'}`}>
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
                    {!out && text.outcome === 'conversation' && (
                        <button
                            type="button"
                            className="ml-2 text-primary underline"
                            onClick={() =>
                                router.post(
                                    `/clients/${clientId}/texts/${text.id}/ticket`,
                                    {},
                                    { preserveScroll: true },
                                )
                            }
                        >
                            Make a ticket
                        </button>
                    )}
                </p>
                {text.detail && !out && text.outcome === 'conversation' && (
                    <p className="text-xs text-muted-foreground">{text.detail}</p>
                )}
            </div>
        </li>
    );
}

export default function ClientTexts({ client, texts, contacts, ready, can_call }: Props) {
    const reachable = contacts.filter((c) => !c.opted_out);
    const form = useForm({
        contact_id: reachable[0] ? String(reachable[0].id) : '',
        body: '',
    });
    const contact = contacts.find((c) => String(c.id) === form.data.contact_id);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((d) => ({ contact_id: Number(d.contact_id), body: d.body }));
        form.post(`/clients/${client.id}/texts`, {
            preserveScroll: true,
            onSuccess: () => form.setData('body', ''),
        });
    }

    return (
        <ClientLayout client={client}>
            <div className="space-y-6">
                <Panel
                    title="Texts"
                    description="Every text with this client's contacts, on tickets or not. Replies to a text sent here come back here."
                >
                    {texts.length === 0 ? (
                        <p className="text-sm text-muted-foreground">No texts with this client yet.</p>
                    ) : (
                        <ul className="space-y-3">
                            {texts.map((text) => (
                                <Bubble key={text.id} text={text} clientId={client.id} />
                            ))}
                        </ul>
                    )}
                </Panel>
                <Panel title="Send a text">
                    {!ready ? (
                        <div className="space-y-3 text-sm text-muted-foreground">
                            <p>Texting is off until Twilio is connected.</p>
                            <ButtonLink href="/settings/integrations#twilio" variant="outline">
                                Integrations
                            </ButtonLink>
                        </div>
                    ) : contacts.length === 0 ? (
                        <p className="text-sm text-muted-foreground">
                            No contact has a mobile number yet. Add one on the Contacts tab.
                        </p>
                    ) : (
                        <form onSubmit={submit} className="space-y-3">
                            <div className="grid gap-3 sm:grid-cols-[16rem_1fr] sm:items-end">
                                <Field label="To" error={form.errors.contact_id}>
                                    <Select
                                        value={form.data.contact_id}
                                        onChange={(e) => form.setData('contact_id', e.target.value)}
                                    >
                                        {contacts.map((c) => (
                                            <option key={c.id} value={c.id} disabled={c.opted_out}>
                                                {c.name}, {c.phone}
                                                {c.opted_out ? ' (replied STOP)' : ''}
                                            </option>
                                        ))}
                                    </Select>
                                </Field>
                                {can_call && contact && (
                                    <div>
                                        <CallBackButton phone={contact.phone} contactId={contact.id} />
                                    </div>
                                )}
                            </div>
                            <Field
                                label="Message"
                                error={form.errors.body}
                                hint="For account and service matters, not marketing. Their reply lands here, not on a ticket."
                            >
                                <Textarea
                                    rows={3}
                                    maxLength={1400}
                                    value={form.data.body}
                                    onChange={(e) => form.setData('body', e.target.value)}
                                />
                            </Field>
                            <div className="flex justify-end">
                                <Button type="submit" disabled={form.processing || !form.data.body.trim() || !contact}>
                                    Send text
                                </Button>
                            </div>
                        </form>
                    )}
                </Panel>
            </div>
        </ClientLayout>
    );
}
