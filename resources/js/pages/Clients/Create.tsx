import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { type CustomFieldDefinition, CustomFieldInputs, type CustomValues } from '@/components/CustomFields';
import { Button, Field, Input, PageHeader, Panel, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

export default function ClientsCreate({ custom_fields }: { custom_fields: CustomFieldDefinition[] }) {
    const form = useForm({ name: '', email: '', phone: '', notes: '', custom_fields: {} as CustomValues });
    const errors = form.errors as Record<string, string | undefined>;

    function submit(event: FormEvent) {
        event.preventDefault();
        form.post('/clients');
    }

    return (
        <AppLayout title="New client">
            <PageHeader title="New client" />
            <Panel>
                <form onSubmit={submit} className="max-w-lg space-y-4">
                    <Field label="Name" error={errors.name}>
                        <Input value={form.data.name} onChange={(event) => form.setData('name', event.target.value)} />
                    </Field>
                    <Field label="Email" error={errors.email}>
                        <Input
                            type="email"
                            value={form.data.email}
                            onChange={(event) => form.setData('email', event.target.value)}
                        />
                    </Field>
                    <Field label="Phone" error={errors.phone}>
                        <Input
                            value={form.data.phone}
                            onChange={(event) => form.setData('phone', event.target.value)}
                        />
                    </Field>
                    <Field label="Notes" error={errors.notes}>
                        <Textarea
                            rows={3}
                            value={form.data.notes}
                            onChange={(event) => form.setData('notes', event.target.value)}
                        />
                    </Field>
                    <CustomFieldInputs
                        fields={custom_fields}
                        values={form.data.custom_fields}
                        onChange={(values) => form.setData('custom_fields', values)}
                        errors={errors}
                    />
                    <Button type="submit" disabled={form.processing}>
                        Create client
                    </Button>
                </form>
            </Panel>
        </AppLayout>
    );
}
