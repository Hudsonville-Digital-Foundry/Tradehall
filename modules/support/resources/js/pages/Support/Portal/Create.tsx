import { Form } from '@inertiajs/react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { titleCase } from '@/lib/format';

import { AttachmentsField } from '../Thread';
import { priorities } from '../types';

export default function PortalCreateTicket() {
    return (
        <AppLayout title="New request">
            <PageHeader title="New request" description="Tell us what's going on and we'll follow up." />
            <Panel>
                <Form action="/portal/tickets" method="post" className="max-w-2xl space-y-4">
                    {({ errors, processing }) => (
                        <>
                            <Field label="Subject" error={errors.subject}>
                                <input name="subject" className={inputClass} />
                            </Field>
                            <Field label="Details" error={errors.body}>
                                <textarea name="body" rows={6} className={inputClass} />
                            </Field>
                            <AttachmentsField errors={errors} />
                            <Field label="How urgent is it?" error={errors.priority}>
                                <select name="priority" defaultValue="normal" className={inputClass}>
                                    {priorities.map((priority) => (
                                        <option key={priority} value={priority}>
                                            {titleCase(priority)}
                                        </option>
                                    ))}
                                </select>
                            </Field>
                            <Button type="submit" disabled={processing}>
                                Send request
                            </Button>
                        </>
                    )}
                </Form>
            </Panel>
        </AppLayout>
    );
}
