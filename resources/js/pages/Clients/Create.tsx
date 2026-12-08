import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { type CustomFieldDefinition, CustomFieldInputs, type CustomValues } from '@/components/CustomFields';
import { Button, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

export default function ClientsCreate({
    custom_fields,
    parents,
    parent_id,
}: {
    custom_fields: CustomFieldDefinition[];
    parents: { id: number; name: string }[];
    parent_id: number | null;
}) {
    const form = useForm({
        name: '',
        email: '',
        phone: '',
        notes: '',
        parent_id: parent_id ? String(parent_id) : '',
        custom_fields: {} as CustomValues,
    });
    const errors = form.errors as Record<string, string | undefined>;

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({ ...data, parent_id: data.parent_id ? Number(data.parent_id) : null }));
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
                    {parents.length > 0 && (
                        <Field
                            label="Sub-brand of"
                            error={errors.parent_id}
                            hint="For a business an owner runs alongside another one you look after."
                        >
                            <Select
                                value={form.data.parent_id}
                                onChange={(event) => form.setData('parent_id', event.target.value)}
                            >
                                <option value="">None, it stands alone</option>
                                {parents.map((parent) => (
                                    <option key={parent.id} value={parent.id}>
                                        {parent.name}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                    )}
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
