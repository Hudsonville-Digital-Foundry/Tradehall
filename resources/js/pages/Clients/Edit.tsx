import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, ButtonLink, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { Client } from '@/types';

export default function ClientsEdit({
    client,
    parents,
    has_sub_brands,
}: {
    client: Client;
    parents: { id: number; name: string }[];
    has_sub_brands: boolean;
}) {
    const form = useForm({
        name: client.name,
        email: client.email ?? '',
        phone: client.phone ?? '',
        notes: client.notes ?? '',
        parent_id: client.parent_id ? String(client.parent_id) : '',
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            email: data.email || null,
            phone: data.phone || null,
            notes: data.notes || null,
            parent_id: data.parent_id ? Number(data.parent_id) : null,
        }));
        form.put(`/clients/${client.id}`);
    }

    return (
        <AppLayout title={`Edit ${client.name}`}>
            <PageHeader title={`Edit ${client.name}`} />
            <Panel>
                <form onSubmit={submit} className="max-w-lg space-y-4">
                    <Field label="Name" error={form.errors.name}>
                        <Input value={form.data.name} onChange={(event) => form.setData('name', event.target.value)} />
                    </Field>
                    <Field
                        label="Sub-brand of"
                        error={form.errors.parent_id}
                        hint={
                            has_sub_brands
                                ? 'This client has sub-brands of its own, so it stays at the top.'
                                : 'For a business an owner runs alongside another one you look after.'
                        }
                    >
                        <Select
                            value={form.data.parent_id}
                            disabled={has_sub_brands}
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
                    <Field label="Email" error={form.errors.email}>
                        <Input
                            type="email"
                            value={form.data.email}
                            onChange={(event) => form.setData('email', event.target.value)}
                        />
                    </Field>
                    <Field label="Phone" error={form.errors.phone}>
                        <Input
                            value={form.data.phone}
                            onChange={(event) => form.setData('phone', event.target.value)}
                        />
                    </Field>
                    <Field label="Notes" error={form.errors.notes}>
                        <Textarea
                            rows={3}
                            value={form.data.notes}
                            onChange={(event) => form.setData('notes', event.target.value)}
                        />
                    </Field>
                    <div className="flex gap-2">
                        <Button type="submit" disabled={form.processing}>
                            Save client
                        </Button>
                        <ButtonLink href={`/clients/${client.id}`} variant="ghost">
                            Cancel
                        </ButtonLink>
                    </div>
                </form>
            </Panel>
        </AppLayout>
    );
}
