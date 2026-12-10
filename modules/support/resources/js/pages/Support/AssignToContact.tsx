import { router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, Input, Select } from '@/components/ui';

export interface AssignContact {
    id: number;
    name: string;
    phone: string | null;
}

export interface AssignClient {
    id: number;
    name: string;
    contacts: AssignContact[];
}

// AssignToContact says who a text or call from an unknown number came from, which saves the number
// on the contact and opens a ticket. action is the record's URL, such as /support/texts/4.
export default function AssignToContact({
    action,
    clients,
    name = '',
}: {
    action: string;
    clients: AssignClient[];
    name?: string;
}) {
    const form = useForm({ client_id: '', contact_id: '', name });
    const { data, setData, errors, processing } = form;
    const client = clients.find((c) => String(c.id) === data.client_id);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((d) =>
            d.contact_id === 'new' || d.contact_id === ''
                ? { client_id: d.client_id ? Number(d.client_id) : null, name: d.name }
                : { contact_id: Number(d.contact_id) },
        );
        form.post(`${action}/assignment`, { preserveScroll: true });
    }

    return (
        <form onSubmit={submit} className="grid gap-3 sm:grid-cols-3 sm:items-start">
            <Field label="Client" error={errors.client_id}>
                <Select
                    value={data.client_id}
                    onChange={(e) => {
                        setData((d) => ({
                            ...d,
                            client_id: e.target.value,
                            contact_id: '',
                        }));
                    }}
                >
                    <option value="">Choose a client</option>
                    {clients.map((c) => (
                        <option key={c.id} value={c.id}>
                            {c.name}
                        </option>
                    ))}
                </Select>
            </Field>
            <Field label="Who sent it" error={errors.contact_id}>
                <Select
                    value={data.contact_id}
                    disabled={!client}
                    onChange={(e) => setData('contact_id', e.target.value)}
                >
                    <option value="">A new contact</option>
                    {client?.contacts.map((c) => (
                        <option key={c.id} value={c.id}>
                            {c.name}
                            {c.phone ? ` (has ${c.phone})` : ''}
                        </option>
                    ))}
                </Select>
            </Field>
            {data.contact_id === '' ? (
                <Field label="Their name" error={errors.name}>
                    <Input
                        value={data.name}
                        onChange={(e) => setData('name', e.target.value)}
                        placeholder="Jake Smith"
                    />
                </Field>
            ) : (
                <p className="text-xs text-muted-foreground sm:field-offset">
                    The number is saved on the contact unless they already have one.
                </p>
            )}
            <div className="flex gap-2 sm:col-span-3 sm:justify-end">
                <Button
                    type="button"
                    variant="ghost"
                    disabled={processing}
                    onClick={() => router.post(`${action}/dismissal`, {}, { preserveScroll: true })}
                >
                    Dismiss
                </Button>
                <Button type="submit" disabled={processing || !data.client_id}>
                    Open ticket
                </Button>
            </div>
        </form>
    );
}
