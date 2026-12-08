import { Form, Link } from '@inertiajs/react';

import { type CustomFieldPanel, CustomFieldsPanel } from '@/components/CustomFields';
import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { titleCase } from '@/lib/format';
import type { Client, UserSummary } from '@/types';

import { PriorityBadge, StatusBadge } from './Badges';
import Thread, { AttachmentsField } from './Thread';
import { type Reply, type TextRecipient, type Ticket, priorities, statusLabels } from './types';

interface Props {
    custom_fields: CustomFieldPanel;
    ticket: Ticket;
    client: Client;
    replies: Reply[];
    staff: UserSummary[];
    can_manage: boolean;
    texting: TextRecipient[];
}

function textingNote(texting: TextRecipient[]) {
    const reachable = texting.filter((r) => !r.opted_out);
    const stopped = texting.filter((r) => r.opted_out);
    const name = (r: TextRecipient) => (r.name ? `${r.name} at ${r.formatted}` : r.formatted);
    return (
        <p className="rounded-md bg-info/10 px-3 py-2 text-sm text-foreground">
            {reachable.length > 0 && <>Replies are also texted to {reachable.map(name).join(' and ')}. </>}
            {stopped.length > 0 && <>{stopped.map(name).join(' and ')} replied STOP, so they won't get texts. </>}
            Internal notes are never texted.
        </p>
    );
}

export default function TicketsShow({ custom_fields, ticket, client, replies, staff, can_manage, texting }: Props) {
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
                        <PriorityBadge priority={ticket.priority} />
                        <StatusBadge status={ticket.status} label={statusLabels[ticket.status]} />
                    </>
                }
            />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_18rem]">
                <div className="space-y-6">
                    <Thread replies={replies} attachmentsUrl={`/tickets/${ticket.id}/attachments/`} />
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
                                        {texting.length > 0 && textingNote(texting)}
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
                            <Form action={`/tickets/${ticket.id}`} method="patch" className="space-y-3">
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
                    <CustomFieldsPanel panel={custom_fields} />
                </div>
            </div>
        </AppLayout>
    );
}
