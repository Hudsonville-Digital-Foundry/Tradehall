import { Form } from '@inertiajs/react';

import { type CustomFieldPanel, PortalCustomFields } from '@/components/CustomFields';
import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { ReplyChannel } from '@/types';

import Thread, { AttachmentsField } from '../Thread';
import type { Reply, Ticket } from '../types';

interface PortalReach {
    channel: ReplyChannel;
    to: string[];
}

function HowWeReply({ ticket, reach, canText }: { ticket: Ticket; reach: PortalReach; canText: boolean }) {
    const other: ReplyChannel = reach.channel === 'text' ? 'email' : 'text';
    const how = reach.channel === 'text' ? 'by text' : 'by email';
    return (
        <Form
            action={`/portal/tickets/${ticket.id}/channel`}
            method="put"
            options={{ preserveScroll: true }}
            className="flex flex-wrap items-center justify-between gap-3 rounded-md bg-info/10 px-3 py-2 text-sm text-foreground"
        >
            {({ errors, processing }) => (
                <>
                    <span>
                        We'll reply {how}
                        {reach.to.length > 0 && <> to {reach.to.join(' and ')}</>}. You can always reply here too.
                        {errors.channel && <span className="mt-1 block text-destructive">{errors.channel}</span>}
                    </span>
                    {(other === 'email' || canText) && (
                        <>
                            <input type="hidden" name="channel" value={other} />
                            <Button type="submit" size="sm" variant="outline" disabled={processing}>
                                {other === 'text' ? 'Text me instead' : 'Email me instead'}
                            </Button>
                        </>
                    )}
                </>
            )}
        </Form>
    );
}

export default function PortalTicket({
    ticket,
    replies,
    custom_fields,
    reach,
    can_text,
}: {
    ticket: Ticket;
    replies: Reply[];
    custom_fields?: CustomFieldPanel;
    reach: PortalReach;
    can_text: boolean;
}) {
    return (
        <AppLayout title={ticket.subject}>
            <PageHeader title={ticket.subject} />
            <PortalCustomFields panel={custom_fields} className="mb-6" />
            <div className="max-w-3xl space-y-6">
                <HowWeReply ticket={ticket} reach={reach} canText={can_text} />
                <Thread replies={replies} attachmentsUrl={`/portal/tickets/${ticket.id}/attachments/`} />
                <Panel title="Reply">
                    <Form
                        action={`/portal/tickets/${ticket.id}/replies`}
                        method="post"
                        resetOnSuccess
                        className="space-y-3"
                    >
                        {({ errors, processing }) => (
                            <>
                                <Field label="Message" error={errors.body}>
                                    <textarea name="body" rows={4} className={inputClass} />
                                </Field>
                                <AttachmentsField errors={errors} />
                                <Button type="submit" disabled={processing}>
                                    Send
                                </Button>
                            </>
                        )}
                    </Form>
                </Panel>
            </div>
        </AppLayout>
    );
}
