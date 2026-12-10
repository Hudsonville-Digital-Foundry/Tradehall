import { router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import {
    type Cadence,
    cadenceLabels,
    categoryLabels,
    type Kind,
    kindLabels,
    type Status,
    statusLabels,
} from './shared';

interface Cost {
    id: number;
    account_id: number | null;
    name: string;
    category: string;
    amount: string;
    cadence: Cadence;
    status: Status;
    kind: Kind;
    client_id: number | null;
    starts_on: string | null;
    next_charge_on: string | null;
    notes: string | null;
}

interface Props {
    cost: Cost | null;
    account_id: number | null;
    accounts: { id: number; name: string }[];
    clients: { id: number; name: string }[];
    categories: string[];
}

const statusHints: Record<Status, string> = {
    running: 'Paid now.',
    proposed: 'Suggested, not decided. Counts in the forecast.',
    planned: 'Decided, not started. Counts in the forecast.',
    deferred: 'Put off. Kept for the record, left out of the forecast.',
    cut: 'Cancelled or decided against. Kept for the record.',
};

export default function CostForm({ cost, account_id, accounts, clients, categories }: Props) {
    const form = useForm({
        account_id: account_id ? String(account_id) : '',
        name: cost?.name ?? '',
        category: cost?.category ?? 'hosting',
        amount: cost?.amount ?? '',
        cadence: cost?.cadence ?? ('monthly' as Cadence),
        status: cost?.status ?? ('running' as Status),
        kind: cost?.kind ?? ('overhead' as Kind),
        client_id: cost?.client_id ? String(cost.client_id) : '',
        starts_on: cost?.starts_on ?? '',
        next_charge_on: cost?.next_charge_on ?? '',
        notes: cost?.notes ?? '',
    });
    const errors = form.errors as Record<string, string | undefined>;

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            account_id: data.account_id ? Number(data.account_id) : null,
            client_id: data.kind === 'pass_through' && data.client_id ? Number(data.client_id) : null,
            starts_on: data.starts_on || null,
            next_charge_on: data.next_charge_on || null,
        }));
        if (cost) {
            form.put(`/backoffice/costs/${cost.id}`);
        } else {
            form.post('/backoffice/costs');
        }
    }

    function remove() {
        if (cost && confirm(`Remove ${cost.name}? To keep it on record, set its status to Cut instead.`)) {
            router.delete(`/backoffice/costs/${cost.id}`);
        }
    }

    const title = cost ? 'Edit cost' : 'New cost';
    const chargeLabel =
        form.data.cadence === 'yearly'
            ? 'Renews on'
            : form.data.cadence === 'one_time'
              ? 'Charged on'
              : 'Next bill (optional)';

    return (
        <AppLayout title={title}>
            <PageHeader title={title} description="Something the business pays for." />
            <form onSubmit={submit} className="space-y-6">
                <Panel title="Cost">
                    <div className="grid items-start gap-4 md:grid-cols-2">
                        <Field
                            label="Name"
                            error={errors.name}
                            hint="Such as Portal droplet or hudsonvilledigital.com."
                        >
                            <Input
                                value={form.data.name}
                                onChange={(event) => form.setData('name', event.target.value)}
                            />
                        </Field>
                        <Field label="Account" error={errors.account_id} hint="The vendor it's billed under.">
                            <Select
                                value={form.data.account_id}
                                onChange={(event) => form.setData('account_id', event.target.value)}
                            >
                                <option value="">No account</option>
                                {accounts.map((account) => (
                                    <option key={account.id} value={account.id}>
                                        {account.name}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        <Field label="Amount" error={errors.amount} hint="What each charge costs.">
                            <Input
                                inputMode="decimal"
                                value={form.data.amount}
                                onChange={(event) => form.setData('amount', event.target.value)}
                            />
                        </Field>
                        <Field label="Charged" error={errors.cadence}>
                            <Select
                                value={form.data.cadence}
                                onChange={(event) => form.setData('cadence', event.target.value as Cadence)}
                            >
                                {Object.entries(cadenceLabels).map(([value, label]) => (
                                    <option key={value} value={value}>
                                        {label}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        <Field label="Category" error={errors.category}>
                            <Select
                                value={form.data.category}
                                onChange={(event) => form.setData('category', event.target.value)}
                            >
                                {categories.map((category) => (
                                    <option key={category} value={category}>
                                        {categoryLabels[category] ?? category}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        <Field label="Status" error={errors.status} hint={statusHints[form.data.status]}>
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
                        <Field
                            label="Who it's for"
                            error={errors.kind}
                            hint="Pass-through costs are paid for a client and billed back."
                        >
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
                        {form.data.kind === 'pass_through' && (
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
                        )}
                        <Field label="Starts" error={errors.starts_on} hint="Leave empty for costs already running.">
                            <Input
                                type="date"
                                value={form.data.starts_on}
                                onChange={(event) => form.setData('starts_on', event.target.value)}
                            />
                        </Field>
                        <Field
                            label={chargeLabel}
                            error={errors.next_charge_on}
                            hint={
                                form.data.cadence === 'monthly'
                                    ? undefined
                                    : 'Reminders go out 30, 7, and 1 days before.'
                            }
                        >
                            <Input
                                type="date"
                                value={form.data.next_charge_on}
                                onChange={(event) => form.setData('next_charge_on', event.target.value)}
                            />
                        </Field>
                    </div>
                    <div className="mt-4">
                        <Field label="Notes" error={errors.notes} hint="Never put passwords or recovery codes here.">
                            <Textarea
                                rows={4}
                                value={form.data.notes}
                                onChange={(event) => form.setData('notes', event.target.value)}
                            />
                        </Field>
                    </div>
                </Panel>
                <div className="flex justify-between">
                    <div>
                        {cost && (
                            <Button type="button" variant="outline" onClick={remove}>
                                Remove
                            </Button>
                        )}
                    </div>
                    <Button type="submit" disabled={form.processing}>
                        Save
                    </Button>
                </div>
            </form>
        </AppLayout>
    );
}
