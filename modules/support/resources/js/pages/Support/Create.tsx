import { Form } from '@inertiajs/react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { titleCase } from '@/lib/format';
import type { Client } from '@/types';

import { AttachmentsField } from './Thread';
import { priorities } from './types';

export default function CreateTicket({ clients, client_id }: { clients: Client[]; client_id: number | null }) {
    return (
        <AppLayout title="New ticket">
            <PageHeader
                title="New ticket"
                description="Log a request that came in by phone or in person. The client gets the first message by email, like a reply."
            />
            <Panel>
                <Form action="/tickets" method="post" className="max-w-2xl space-y-4">
                    {({ errors, processing }) => (
                        <>
                            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
                                <Field label="Client" error={errors.client_id}>
                                    <select name="client_id" defaultValue={client_id ?? ''} className={inputClass}>
                                        <option value="">Choose a client</option>
                                        {clients.map((client) => (
                                            <option key={client.id} value={client.id}>
                                                {client.name}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                                <Field label="Priority" error={errors.priority}>
                                    <select name="priority" defaultValue="normal" className={inputClass}>
                                        {priorities.map((priority) => (
                                            <option key={priority} value={priority}>
                                                {titleCase(priority)}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                            </div>
                            <Field label="Subject" error={errors.subject}>
                                <input name="subject" className={inputClass} />
                            </Field>
                            <Field label="Details" error={errors.body}>
                                <textarea name="body" rows={6} className={inputClass} />
                            </Field>
                            <AttachmentsField errors={errors} />
                            <Button type="submit" disabled={processing}>
                                Open ticket
                            </Button>
                        </>
                    )}
                </Form>
            </Panel>
        </AppLayout>
    );
}
