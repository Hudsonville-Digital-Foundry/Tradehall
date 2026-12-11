import { Form, Link } from '@inertiajs/react';

import { type CustomFieldPanel, CustomFieldsPanel } from '@/components/CustomFields';
import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { titleCase } from '@/lib/format';
import type { Client, EmailTracking, TrackedEmail, UserSummary } from '@/types';

import { PriorityBadge, StatusBadge } from './Badges';
import { CallBackButton } from './Calls';
import Thread, { AttachmentsField } from './Thread';
import { type Reach, type Reply, type Ticket, channelLabels, priorities, statusLabels } from './types';

interface Props {
    custom_fields: CustomFieldPanel;
    ticket: Ticket;
    client: Client;
    replies: Reply[];
    staff: UserSummary[];
    can_manage: boolean;
    reach: Reach;
    call_back: { phone: string; formatted: string; name: string; contact_id: number | null } | null;
    email_tracking: EmailTracking;
    reply_emails: Record<string, TrackedEmail[]>;
}

function reachNote(reach: Reach) {
    const texts = (reach.texts ?? []).map((r) => (r.name ? `${r.name} at ${r.formatted}` : r.formatted));
    const emails = (reach.emails ?? []).map((r) => (r.name ? `${r.name} at ${r.address}` : r.address));
    return (
        <p className={`rounded-md px-3 py-2 text-sm text-foreground ${reach.note ? 'bg-warning/10' : 'bg-info/10'}`}>
            {texts.length > 0 && <>Replies are texted to {texts.join(' and ')}. </>}
            {emails.length > 0 && <>Replies are emailed to {emails.join(' and ')}. </>}
            {reach.note && <>{reach.note} </>}
            Internal notes stay with staff.
        </p>
    );
}

function ChannelRequest({ ticket }: { ticket: Ticket }) {
    if (!ticket.channel_request) return null;
    const asked = ticket.channel_request === 'text' ? 'text messages' : 'email';
    return (
        <div className="space-y-2 rounded-md bg-warning/10 px-3 py-2 text-sm text-foreground">
            <p>The client's last message reads like they'd rather hear back by {asked}. Check it, then choose.</p>
            <div className="flex flex-wrap gap-2">
                <Form action={`/tickets/${ticket.id}/channel`} method="put" options={{ preserveScroll: true }}>
                    <input type="hidden" name="channel" value={ticket.channel_request} />
                    <Button type="submit" size="sm">
                        Switch to {asked}
                    </Button>
                </Form>
                <Form action={`/tickets/${ticket.id}/channel`} method="put" options={{ preserveScroll: true }}>
                    <input type="hidden" name="channel" value={ticket.channel} />
                    <Button type="submit" size="sm" variant="outline">
                        Keep {channelLabels[ticket.channel].toLowerCase()}
                    </Button>
                </Form>
            </div>
        </div>
    );
}

export default function TicketsShow({
    custom_fields,
    ticket,
    client,
    replies,
    email_tracking,
    reply_emails,
    staff,
    can_manage,
    reach,
    call_back,
}: Props) {
    return (
        <AppLayout title={ticket.subject}>
            <PageHeader
                title={ticket.subject}
                description={
                    <Link href={`/clients/${client.id}/tickets`} className="text-primary hover:underline">
                        {client.name}
                    </Link>
                }
                actions={
                    <>
                        {call_back && <CallBackButton phone={call_back.phone} contactId={call_back.contact_id} />}
                        <PriorityBadge priority={ticket.priority} />
                        <StatusBadge status={ticket.status} label={statusLabels[ticket.status]} />
                    </>
                }
            />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_18rem]">
                <div className="space-y-6">
                    <Thread
                        replies={replies}
                        attachmentsUrl={`/tickets/${ticket.id}/attachments/`}
                        emails={{ tracking: email_tracking, byReply: reply_emails }}
                    />
                    {can_manage && (
                        <Panel title="Reply">
                            <Form
                                action={`/tickets/${ticket.id}/replies`}
                                method="post"
                                resetOnSuccess
                                className="space-y-3"
                            >
                                {({ errors, processing }) => (
                                    <>
                                        <ChannelRequest ticket={ticket} />
                                        {reachNote(reach)}
                                        <Field label="Message" error={errors.body}>
                                            <textarea name="body" rows={5} className={inputClass} />
                                        </Field>
                                        <AttachmentsField errors={errors} />
                                        <div className="flex flex-wrap items-center justify-between gap-3">
                                            <label className="flex items-center gap-2 text-sm text-muted-foreground">
                                                <input type="checkbox" name="internal" value="true" /> Internal note
                                                (staff only)
                                            </label>
                                            <Button type="submit" disabled={processing}>
                                                Send
                                            </Button>
                                        </div>
                                    </>
                                )}
                            </Form>
                        </Panel>
                    )}
                </div>
                <div className="space-y-6">
                    {can_manage && (
                        <Panel title="Details">
                            {/* Keyed on the saved values, so a change someone else makes while the page is open shows here too. */}
                            <Form
                                key={`${ticket.status}:${ticket.priority}:${ticket.assignee_id}`}
                                action={`/tickets/${ticket.id}`}
                                method="patch"
                                className="space-y-3"
                            >
                                {({ errors, processing }) => (
                                    <>
                                        <Field label="Status" error={errors.status}>
                                            <select name="status" defaultValue={ticket.status} className={inputClass}>
                                                {Object.entries(statusLabels).map(([value, label]) => (
                                                    <option key={value} value={value}>
                                                        {label}
                                                    </option>
                                                ))}
                                            </select>
                                        </Field>
                                        <Field label="Priority" error={errors.priority}>
                                            <select
                                                name="priority"
                                                defaultValue={ticket.priority}
                                                className={inputClass}
                                            >
                                                {priorities.map((priority) => (
                                                    <option key={priority} value={priority}>
                                                        {titleCase(priority)}
                                                    </option>
                                                ))}
                                            </select>
                                        </Field>
                                        <Field label="Assignee" error={errors.assignee_id}>
                                            <select
                                                name="assignee_id"
                                                defaultValue={ticket.assignee_id ?? ''}
                                                className={inputClass}
                                            >
                                                <option value="">Unassigned</option>
                                                {staff.map((member) => (
                                                    <option key={member.id} value={member.id}>
                                                        {member.name}
                                                    </option>
                                                ))}
                                            </select>
                                        </Field>
                                        <Button
                                            type="submit"
                                            variant="outline"
                                            disabled={processing}
                                            className="w-full"
                                        >
                                            Save
                                        </Button>
                                    </>
                                )}
                            </Form>
                        </Panel>
                    )}
                    {can_manage && (
                        <Panel title="Replies go by">
                            <Form
                                key={ticket.channel}
                                action={`/tickets/${ticket.id}/channel`}
                                method="put"
                                options={{ preserveScroll: true }}
                                className="space-y-3"
                            >
                                {({ errors, processing }) => (
                                    <>
                                        <Field
                                            label="Channel"
                                            error={errors.channel}
                                            hint="Texted and emailed tickets stay on the channel they came in on until you or the client switch."
                                        >
                                            <select name="channel" defaultValue={ticket.channel} className={inputClass}>
                                                {Object.entries(channelLabels).map(([value, label]) => (
                                                    <option key={value} value={value}>
                                                        {label}
                                                    </option>
                                                ))}
                                            </select>
                                        </Field>
                                        <Button
                                            type="submit"
                                            variant="outline"
                                            disabled={processing}
                                            className="w-full"
                                        >
                                            Switch
                                        </Button>
                                    </>
                                )}
                            </Form>
                        </Panel>
                    )}
                    <CustomFieldsPanel panel={custom_fields} />
                </div>
            </div>
        </AppLayout>
    );
}
