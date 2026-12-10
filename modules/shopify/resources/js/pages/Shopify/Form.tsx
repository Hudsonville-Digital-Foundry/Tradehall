import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Checkbox, Field, Input, PageHeader, Panel, Select } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { SetupSteps, type Setup } from './Setup';

interface Store {
    id: number;
    name: string;
    shop: string;
    app_client_id: string;
    share_percent: string | null;
    share_starts_on: string | null;
    exclude_pos: boolean;
    contract_id: number | null;
}

interface Props {
    store: Store | null;
    clients: { id: number; name: string }[];
    websites: { id: number; client_id: number; name: string; url: string }[];
    contracts: { id: number; client_id: number; number: string; title: string; status: string }[];
    client_id: number | null;
    website_id: number | null;
    setup: Setup;
}

export default function StoreForm({ store, clients, websites, contracts, client_id, website_id, setup }: Props) {
    const form = useForm({
        client_id: client_id ? String(client_id) : '',
        website_id: website_id ? String(website_id) : '',
        name: store?.name ?? '',
        shop: store?.shop ?? '',
        app_client_id: store?.app_client_id ?? '',
        app_secret: '',
        share_percent: store?.share_percent ? String(Number(store.share_percent)) : '',
        share_starts_on: store?.share_starts_on ?? '',
        exclude_pos: store?.exclude_pos ?? false,
        contract_id: store?.contract_id ? String(store.contract_id) : '',
    });
    const errors = form.errors as Record<string, string | undefined>;
    const sites = websites.filter((site) => String(site.client_id) === form.data.client_id);
    const clientContracts = contracts.filter((contract) => String(contract.client_id) === form.data.client_id);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            client_id: Number(data.client_id),
            website_id: data.website_id ? Number(data.website_id) : null,
            share_percent: data.share_percent === '' ? null : data.share_percent,
            share_starts_on: data.share_starts_on || null,
            contract_id: data.contract_id ? Number(data.contract_id) : null,
        }));
        if (store) {
            form.put(`/shopify/${store.id}`);
        } else {
            form.post('/shopify');
        }
    }

    const title = store ? 'Edit store' : 'New Shopify store';

    return (
        <AppLayout title={title}>
            <PageHeader title={title} description="A client's Shopify store, read through a custom app made for it." />
            <form onSubmit={submit} className="space-y-6">
                {!store && (
                    <Panel title="Before you start">
                        <SetupSteps setup={setup} />
                    </Panel>
                )}
                <Panel title="Store">
                    <div className="grid items-start gap-4 md:grid-cols-2">
                        <Field label="Client" error={errors.client_id}>
                            <Select
                                value={form.data.client_id}
                                onChange={(event) => {
                                    form.setData((data) => ({
                                        ...data,
                                        client_id: event.target.value,
                                        website_id: '',
                                        contract_id: '',
                                    }));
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
                        <Field label="Website" error={errors.website_id} hint="Its page then shows the store's sales.">
                            <Select
                                value={form.data.website_id}
                                onChange={(event) => form.setData('website_id', event.target.value)}
                            >
                                <option value="">None</option>
                                {sites.map((site) => (
                                    <option key={site.id} value={site.id}>
                                        {site.name}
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
                        <Field
                            label="Store domain"
                            error={errors.shop}
                            hint="Its myshopify.com domain, such as tcb.myshopify.com."
                        >
                            <Input
                                value={form.data.shop}
                                onChange={(event) => form.setData('shop', event.target.value)}
                            />
                        </Field>
                        <Field label="App client ID" error={errors.app_client_id}>
                            <Input
                                autoComplete="off"
                                value={form.data.app_client_id}
                                onChange={(event) => form.setData('app_client_id', event.target.value)}
                            />
                        </Field>
                        <Field
                            label="App client secret"
                            error={errors.app_secret}
                            hint={
                                store ? 'Leave empty to keep the saved one.' : 'Encrypted here and never shown again.'
                            }
                        >
                            <Input
                                type="password"
                                autoComplete="off"
                                value={form.data.app_secret}
                                onChange={(event) => form.setData('app_secret', event.target.value)}
                            />
                        </Field>
                    </div>
                </Panel>
                <Panel
                    title="Revenue share"
                    description="A share of the store's gross profit: net sales of items with a cost per item, less that cost. Tax, shipping, and fees aren't counted."
                >
                    <div className="grid items-start gap-4 md:grid-cols-2">
                        <Field
                            label="Share of gross profit (%)"
                            error={errors.share_percent}
                            hint="Leave empty if the store pays no share."
                        >
                            <Input
                                inputMode="decimal"
                                value={form.data.share_percent}
                                onChange={(event) => form.setData('share_percent', event.target.value)}
                            />
                        </Field>
                        <Field label="Counts from" error={errors.share_starts_on}>
                            <Input
                                type="date"
                                value={form.data.share_starts_on}
                                onChange={(event) => form.setData('share_starts_on', event.target.value)}
                            />
                        </Field>
                        <Field
                            label="Contract"
                            error={errors.contract_id}
                            hint="Shares are billed only once this contract is signed."
                        >
                            <Select
                                value={form.data.contract_id}
                                onChange={(event) => form.setData('contract_id', event.target.value)}
                            >
                                <option value="">None</option>
                                {clientContracts.map((contract) => (
                                    <option key={contract.id} value={contract.id}>
                                        {contract.number} {contract.title} ({contract.status})
                                    </option>
                                ))}
                            </Select>
                        </Field>
                    </div>
                    <label className="mt-4 flex items-center gap-2 text-sm">
                        <Checkbox
                            checked={form.data.exclude_pos}
                            onChange={(event) => form.setData('exclude_pos', event.target.checked)}
                        />
                        Leave Shopify POS sales out. Every other channel that runs through Shopify counts.
                    </label>
                </Panel>
                <Button type="submit" disabled={form.processing}>
                    {store ? 'Save' : 'Add store'}
                </Button>
            </form>
        </AppLayout>
    );
}
