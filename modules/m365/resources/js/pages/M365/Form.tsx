import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Checkbox, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import type { AdminAccess } from './shared';

interface Tenant {
    id: number;
    name: string;
    domain: string;
    tenant_id: string | null;
    admin_access: AdminAccess;
    gdap_expires_on: string | null;
    notes: string | null;
    portal_visible: boolean;
    seats_follow_microsoft: boolean;
}

interface Props {
    tenant: Tenant | null;
    clients: { id: number; name: string }[];
    client_id: number | null;
}

export default function TenantForm({ tenant, clients, client_id }: Props) {
    const form = useForm({
        client_id: client_id ? String(client_id) : '',
        name: tenant?.name ?? '',
        domain: tenant?.domain ?? '',
        tenant_id: tenant?.tenant_id ?? '',
        admin_access: tenant?.admin_access ?? 'gdap',
        gdap_expires_on: tenant?.gdap_expires_on ?? '',
        notes: tenant?.notes ?? '',
        portal_visible: tenant?.portal_visible ?? true,
        seats_follow_microsoft: tenant?.seats_follow_microsoft ?? false,
    });
    const errors = form.errors as Record<string, string | undefined>;

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            client_id: Number(data.client_id),
            gdap_expires_on: data.admin_access === 'gdap' && data.gdap_expires_on ? data.gdap_expires_on : null,
        }));
        if (tenant) {
            form.put(`/m365/${tenant.id}`);
        } else {
            form.post('/m365');
        }
    }

    const title = tenant ? 'Edit tenant' : 'New Microsoft 365 tenant';

    return (
        <AppLayout title={title}>
            <PageHeader
                title={title}
                description="A client's Microsoft 365 organization. Keep admin passwords in your password manager, not here."
            />
            <form onSubmit={submit} className="space-y-6">
                <Panel title="Tenant">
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
                        <Field label="Default domain" error={errors.domain} hint="Such as contoso.onmicrosoft.com.">
                            <Input
                                value={form.data.domain}
                                onChange={(event) => form.setData('domain', event.target.value)}
                            />
                        </Field>
                        <Field label="Tenant ID" error={errors.tenant_id} hint="Optional. The directory ID from Entra.">
                            <Input
                                value={form.data.tenant_id}
                                onChange={(event) => form.setData('tenant_id', event.target.value)}
                            />
                        </Field>
                        <Field label="How you reach it" error={errors.admin_access}>
                            <Select
                                value={form.data.admin_access}
                                onChange={(event) => form.setData('admin_access', event.target.value as AdminAccess)}
                            >
                                <option value="gdap">GDAP relationship</option>
                                <option value="admin_account">Admin account the client gave us</option>
                                <option value="none">No admin access</option>
                            </Select>
                        </Field>
                        {form.data.admin_access === 'gdap' && (
                            <Field
                                label="GDAP ends on"
                                error={errors.gdap_expires_on}
                                hint="Reminders go out 30, 7, and 1 days before."
                            >
                                <Input
                                    type="date"
                                    value={form.data.gdap_expires_on}
                                    onChange={(event) => form.setData('gdap_expires_on', event.target.value)}
                                />
                            </Field>
                        )}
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
                            checked={form.data.seats_follow_microsoft}
                            onChange={(event) => form.setData('seats_follow_microsoft', event.target.checked)}
                        />
                        <span>
                            <span className="font-medium text-foreground">Let syncs set seats from Microsoft</span>
                            <span className="block text-muted-foreground">
                                Once the tenant is connected, each sync sets every subscription's seats to what
                                Microsoft reports, and any agreement they bill follows. Off, syncs only fill in seats in
                                use.
                            </span>
                        </span>
                    </label>
                </Panel>
                <div className="flex justify-end">
                    <Button type="submit" disabled={form.processing}>
                        {tenant ? 'Save changes' : 'Add tenant'}
                    </Button>
                </div>
            </form>
        </AppLayout>
    );
}
