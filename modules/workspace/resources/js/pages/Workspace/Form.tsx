import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Checkbox, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

interface Customer {
    id: number;
    name: string;
    domain: string;
    admin_email: string | null;
    notes: string | null;
    portal_visible: boolean;
    seats_follow_assigned: boolean;
}

interface Props {
    customer: Customer | null;
    clients: { id: number; name: string }[];
    client_id: number | null;
}

export default function CustomerForm({ customer, clients, client_id }: Props) {
    const form = useForm({
        client_id: client_id ? String(client_id) : '',
        name: customer?.name ?? '',
        domain: customer?.domain ?? '',
        admin_email: customer?.admin_email ?? '',
        notes: customer?.notes ?? '',
        portal_visible: customer?.portal_visible ?? true,
        seats_follow_assigned: customer?.seats_follow_assigned ?? false,
    });
    const errors = form.errors as Record<string, string | undefined>;

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            client_id: Number(data.client_id),
            admin_email: data.admin_email.trim() === '' ? null : data.admin_email,
        }));
        if (customer) {
            form.put(`/workspace/${customer.id}`);
        } else {
            form.post('/workspace');
        }
    }

    const title = customer ? 'Edit account' : 'New Google Workspace account';

    return (
        <AppLayout title={title}>
            <PageHeader
                title={title}
                description="A client's Google Workspace account. Keep admin passwords in your password manager, not here."
            />
            <form onSubmit={submit} className="space-y-6">
                <Panel title="Account">
                    <div className="grid items-start gap-4 md:grid-cols-2">
                        <Field label="Client" error={errors.client_id}>
                            <Select
                                value={form.data.client_id}
                                onChange={(event) => form.setData('client_id', event.target.value)}
                            >
                                <option value="">Choose a client</option>
                                {clients.map((client) => (
                                    <option key={client.id} value={client.id}>
                                        {client.name}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        <Field label="Name" error={errors.name}>
                            <Input
                                value={form.data.name}
                                onChange={(event) => form.setData('name', event.target.value)}
                            />
                        </Field>
                        <Field label="Primary domain" error={errors.domain} hint="Such as craftcoffee.com.">
                            <Input
                                value={form.data.domain}
                                onChange={(event) => form.setData('domain', event.target.value)}
                            />
                        </Field>
                        <Field
                            label="Admin to act as"
                            error={errors.admin_email}
                            hint="Optional. A super admin of the account, such as you. Syncs read the account as this person."
                        >
                            <Input
                                type="email"
                                value={form.data.admin_email}
                                onChange={(event) => form.setData('admin_email', event.target.value)}
                            />
                        </Field>
                    </div>
                    <div className="mt-4">
                        <Field label="Notes" error={errors.notes} hint="For staff only.">
                            <Textarea
                                rows={3}
                                value={form.data.notes}
                                onChange={(event) => form.setData('notes', event.target.value)}
                            />
                        </Field>
                    </div>
                    <label className="mt-4 flex items-start gap-3 text-sm">
                        <Checkbox
                            className="mt-0.5"
                            checked={form.data.portal_visible}
                            onChange={(event) => form.setData('portal_visible', event.target.checked)}
                        />
                        <span>
                            <span className="font-medium text-foreground">
                                Show its licenses in the client's portal
                            </span>
                            <span className="block text-muted-foreground">
                                They see each license, how many seats are in use, and when it renews. Costs and notes
                                stay private.
                            </span>
                        </span>
                    </label>
                    <label className="mt-4 flex items-start gap-3 text-sm">
                        <Checkbox
                            className="mt-0.5"
                            checked={form.data.seats_follow_assigned}
                            onChange={(event) => form.setData('seats_follow_assigned', event.target.checked)}
                        />
                        <span>
                            <span className="font-medium text-foreground">Let syncs set seats to what's assigned</span>
                            <span className="block text-muted-foreground">
                                Right for a Flexible plan, which Google bills by the licenses assigned. Each sync sets
                                every subscription's seats to that count, and any agreement they bill follows. Off,
                                syncs only fill in seats in use.
                            </span>
                        </span>
                    </label>
                </Panel>
                <div className="flex justify-end">
                    <Button type="submit" disabled={form.processing}>
                        {customer ? 'Save changes' : 'Add account'}
                    </Button>
                </div>
            </form>
        </AppLayout>
    );
}
