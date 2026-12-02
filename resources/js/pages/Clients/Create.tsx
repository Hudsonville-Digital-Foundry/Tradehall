import { Form } from '@inertiajs/react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

export default function ClientsCreate() {
    return (
        <AppLayout title="New client">
            <PageHeader title="New client" />
            <Panel>
                <Form action="/clients" method="post" className="max-w-lg space-y-4">
                    {({ errors, processing }) => (
                        <>
                            <Field label="Name" error={errors.name}>
                                <input name="name" className={inputClass} />
                            </Field>
                            <Field label="Email" error={errors.email}>
                                <input name="email" type="email" className={inputClass} />
                            </Field>
                            <Field label="Phone" error={errors.phone}>
                                <input name="phone" className={inputClass} />
                            </Field>
                            <Field label="Notes" error={errors.notes}>
                                <textarea name="notes" rows={3} className={inputClass} />
                            </Field>
                            <Button type="submit" disabled={processing}>
                                Create client
                            </Button>
                        </>
                    )}
                </Form>
            </Panel>
        </AppLayout>
    );
}
