import { Form } from '@inertiajs/react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import Thread, { AttachmentsField } from '../Thread';
import type { Reply, Ticket } from '../types';

export default function PortalTicket({ ticket, replies }: { ticket: Ticket; replies: Reply[] }) {
    return (
        <AppLayout title={ticket.subject}>
            <PageHeader title={ticket.subject} />
            <div className="max-w-3xl space-y-6">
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
