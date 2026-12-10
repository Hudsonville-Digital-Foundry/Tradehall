import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Checkbox, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { type Kind, kindLabels, type Status, statusLabels } from './shared';

interface Asset {
    id: number;
    name: string;
    kind: Kind;
    status: Status;
    manufacturer: string | null;
    model: string | null;
    serial: string | null;
    assigned_to: string | null;
    purchased_on: string | null;
    warranty_ends_on: string | null;
    ip_address: string | null;
    notes: string | null;
    portal_visible: boolean;
}

interface Props {
    asset: Asset | null;
    clients: { id: number; name: string }[];
    sites: { id: number; client_id: number; name: string }[];
    client_id: number | null;
    site_id: number | null;
}

export default function AssetForm({ asset, clients, sites, client_id, site_id }: Props) {
    const form = useForm({
        client_id: client_id ? String(client_id) : '',
        site_id: site_id ? String(site_id) : '',
        name: asset?.name ?? '',
        kind: asset?.kind ?? ('workstation' as Kind),
        status: asset?.status ?? ('in_use' as Status),
        manufacturer: asset?.manufacturer ?? '',
        model: asset?.model ?? '',
        serial: asset?.serial ?? '',
        assigned_to: asset?.assigned_to ?? '',
        purchased_on: asset?.purchased_on ?? '',
        warranty_ends_on: asset?.warranty_ends_on ?? '',
        ip_address: asset?.ip_address ?? '',
        notes: asset?.notes ?? '',
        portal_visible: asset?.portal_visible ?? true,
    });
    const errors = form.errors as Record<string, string | undefined>;
    const clientSites = sites.filter((site) => String(site.client_id) === form.data.client_id);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            client_id: Number(data.client_id),
            site_id: data.site_id ? Number(data.site_id) : null,
            purchased_on: data.purchased_on || null,
            warranty_ends_on: data.warranty_ends_on || null,
        }));
        if (asset) {
            form.put(`/assets/${asset.id}`);
        } else {
            form.post('/assets');
        }
    }

    const title = asset ? 'Edit asset' : 'New asset';
    const text = (key: 'name' | 'manufacturer' | 'model' | 'serial' | 'assigned_to' | 'ip_address') => ({
        value: form.data[key],
        onChange: (event: React.ChangeEvent<HTMLInputElement>) => form.setData(key, event.target.value),
    });

    return (
        <AppLayout title={title}>
            <PageHeader
                title={title}
                description="A piece of a client's equipment. Keep passwords in your password manager, not here."
            />
            <form onSubmit={submit} className="space-y-6">
                <Panel title="Asset">
                    <div className="grid items-start gap-4 md:grid-cols-2">
                        <Field label="Client" error={errors.client_id}>
                            <Select
                                value={form.data.client_id}
                                onChange={(event) => {
                                    form.setData((data) => ({ ...data, client_id: event.target.value, site_id: '' }));
                                }}
                            >
                                <option value="">Choose a client</option>
                                {clients.map((client) => (
                                    <option key={client.id} value={client.id}>
                                        {client.name}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        <Field label="Site" error={errors.site_id} hint="Add sites from the client's Assets tab.">
                            <Select
                                value={form.data.site_id}
                                onChange={(event) => form.setData('site_id', event.target.value)}
                            >
                                <option value="">No site</option>
                                {clientSites.map((site) => (
                                    <option key={site.id} value={site.id}>
                                        {site.name}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        <Field label="Name" error={errors.name} hint="Such as a hostname or Front desk PC.">
                            <Input {...text('name')} />
                        </Field>
                        <Field label="Kind" error={errors.kind}>
                            <Select
                                value={form.data.kind}
                                onChange={(event) => form.setData('kind', event.target.value as Kind)}
                            >
                                {Object.entries(kindLabels).map(([value, label]) => (
                                    <option key={value} value={value}>
                                        {label}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        <Field label="Manufacturer" error={errors.manufacturer}>
                            <Input {...text('manufacturer')} />
                        </Field>
                        <Field label="Model" error={errors.model}>
                            <Input {...text('model')} />
                        </Field>
                        <Field label="Serial or service tag" error={errors.serial}>
                            <Input {...text('serial')} />
                        </Field>
                        <Field
                            label="Assigned to"
                            error={errors.assigned_to}
                            hint="A person, or a role like Front desk."
                        >
                            <Input {...text('assigned_to')} />
                        </Field>
                        <Field label="Purchased on" error={errors.purchased_on}>
                            <Input
                                type="date"
                                value={form.data.purchased_on}
                                onChange={(event) => form.setData('purchased_on', event.target.value)}
                            />
                        </Field>
                        <Field
                            label="Warranty ends on"
                            error={errors.warranty_ends_on}
                            hint="Reminders go out 30 and 7 days before, and when it ends."
                        >
                            <Input
                                type="date"
                                value={form.data.warranty_ends_on}
                                onChange={(event) => form.setData('warranty_ends_on', event.target.value)}
                            />
                        </Field>
                        <Field label="IP address" error={errors.ip_address} hint="Optional. Staff only.">
                            <Input {...text('ip_address')} />
                        </Field>
                        <Field label="Status" error={errors.status}>
                            <Select
                                value={form.data.status}
                                onChange={(event) => form.setData('status', event.target.value as Status)}
                            >
                                {Object.entries(statusLabels).map(([value, label]) => (
                                    <option key={value} value={value}>
                                        {label}
                                    </option>
                                ))}
                            </Select>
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
                            <span className="font-medium text-foreground">Show it in the client's portal</span>
                            <span className="block text-muted-foreground">
                                They see what it is, where it is, who uses it, and its warranty. The IP address and
                                notes stay private.
                            </span>
                        </span>
                    </label>
                </Panel>
                <div className="flex justify-end">
                    <Button type="submit" disabled={form.processing}>
                        {asset ? 'Save changes' : 'Add asset'}
                    </Button>
                </div>
            </form>
        </AppLayout>
    );
}
