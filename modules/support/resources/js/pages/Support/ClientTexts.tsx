import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { useLiveHighlight } from '@/lib/live-highlight';
import { Button, ButtonLink, Field, Panel, Select, Textarea } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import type { Client } from '@/types';

import { CallBackButton } from './Calls';
import TextBubble, { type ThreadText } from './TextBubble';
import { useCanIntegrations } from '@/components/IntegrationsLink';

interface Contact {
    id: number;
    name: string;
    phone: string;
    opted_out: boolean;
}

interface Props {
    client: Client;
    texts: ThreadText[];
    contacts: Contact[];
    ready: boolean;
    can_call: boolean;
}

export default function ClientTexts({ client, texts, contacts, ready, can_call }: Props) {
    const canIntegrations = useCanIntegrations();
    const highlight = useLiveHighlight(texts, (text) => text.id);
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
                                <TextBubble
                                    key={text.id}
                                    text={text}
                                    clientId={client.id}
                                    className={highlight(text)}
                                />
                            ))}
                        </ul>
                    )}
                </Panel>
                <Panel title="Send a text">
                    {!ready ? (
                        <div className="space-y-3 text-sm text-muted-foreground">
                            <p>Texting is off until Twilio is connected.</p>
                            {canIntegrations && (
                                <ButtonLink href="/settings/integrations#twilio" variant="outline">
                                    Integrations
                                </ButtonLink>
                            )}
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
