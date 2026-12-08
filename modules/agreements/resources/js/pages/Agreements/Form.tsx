import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';

import LinesEditor from './LinesEditor';
import { hours, type Line, type Plan, planPriceLabel, type Pricing, pricingOptions } from './shared';

interface Agreement {
    id: number;
    client_id: number;
    plan_id: number | null;
    name: string;
    pricing: Pricing;
    price: string;
    quantity: number;
    included_hours: string;
    starts_on: string;
    ends_on: string | null;
    billed_count: number;
    notes: string | null;
    lines: Line[];
}

interface Props {
    agreement: Agreement | null;
    clients: { id: number; name: string }[];
    plans: Plan[];
    client_id: number | null;
    plan_id: number | null;
    today: string;
}

export default function AgreementForm({ agreement, clients, plans, client_id, plan_id, today }: Props) {
    const startingPlan = agreement ? undefined : plans.find((p) => p.id === plan_id);
    const form = useForm({
        client_id: client_id ? String(client_id) : '',
        plan_id: (agreement?.plan_id ?? startingPlan?.id ?? '') as number | '',
        name: agreement?.name ?? startingPlan?.name ?? '',
        pricing: agreement?.pricing ?? startingPlan?.pricing ?? ('per_user' as Pricing),
        price: agreement?.price ?? startingPlan?.price ?? '',
        quantity: agreement?.quantity ?? 1,
        included_hours: agreement?.included_hours ?? startingPlan?.included_hours ?? '0',
        starts_on: agreement?.starts_on ?? today,
        ends_on: agreement?.ends_on ?? '',
        notes: agreement?.notes ?? '',
        lines: (agreement?.lines ?? []).map(({ description, quantity, unit_price }) => ({
            description,
            quantity: String(Number(quantity)),
            unit_price,
        })),
    });
    const errors = form.errors as Record<string, string | undefined>;
    const units = form.data.pricing === 'flat' ? 1 : Number(form.data.quantity) || 0;
    const total =
        units * Number(form.data.price || 0) +
        form.data.lines.reduce((sum, line) => sum + Number(line.quantity) * Number(line.unit_price || 0), 0);
    const unit = form.data.pricing === 'per_device' ? 'Devices' : 'Users';

    const choosePlan = (id: string) => {
        const plan = plans.find((p) => String(p.id) === id);
        if (!plan) {
            form.setData('plan_id', '');
            return;
        }
        form.setData((data) => ({
            ...data,
            plan_id: plan.id,
            name: plan.name,
            pricing: plan.pricing,
            price: plan.price,
            included_hours: plan.included_hours,
        }));
    };

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            client_id: Number(data.client_id),
            plan_id: data.plan_id === '' ? null : data.plan_id,
            ends_on: data.ends_on || null,
            notes: data.notes || null,
            quantity: Number(data.quantity),
        }));
        if (agreement) {
            form.put(`/agreements/${agreement.id}`);
        } else {
            form.post('/agreements');
        }
    }

    const title = agreement ? 'Edit agreement' : 'New agreement';

    return (
        <AppLayout title={title}>
            <PageHeader
                title={title}
                description={
                    agreement
                        ? 'Changes apply from the next month billed. Months already billed stay as they were.'
                        : 'Put a client on a monthly plan. The first month bills on the start date.'
                }
            />
            <form onSubmit={submit} className="space-y-6">
                <Panel title="Client and plan">
                    <div className="grid gap-4 md:grid-cols-2">
                        <Field label="Client" error={errors.client_id}>
                            <Select
                                value={form.data.client_id}
                                disabled={!!agreement}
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
                        <Field
                            label="Start from a plan"
                            error={errors.plan_id}
                            hint={plans.length === 0 ? 'Add plans under Settings > Agreement plans.' : undefined}
                        >
                            <Select
                                value={String(form.data.plan_id)}
                                onChange={(event) => choosePlan(event.target.value)}
                            >
                                <option value="">No plan, custom terms</option>
                                {plans.map((plan) => (
                                    <option key={plan.id} value={plan.id}>
                                        {plan.name}, {planPriceLabel(plan)}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                    </div>
                </Panel>
                <Panel
                    title="Terms"
                    description="Copied from the plan when you pick one. Change anything for this client."
                >
                    <div className="grid gap-4 md:grid-cols-2">
                        <Field label="Name on the invoice" error={errors.name}>
                            <Input
                                value={form.data.name}
                                onChange={(event) => form.setData('name', event.target.value)}
                            />
                        </Field>
                        <Field label="Pricing" error={errors.pricing}>
                            <Select
                                value={form.data.pricing}
                                onChange={(event) => form.setData('pricing', event.target.value as Pricing)}
                            >
                                {pricingOptions.map((option) => (
                                    <option key={option.value} value={option.value}>
                                        {option.label}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        <Field
                            label={
                                form.data.pricing === 'flat'
                                    ? 'Monthly price'
                                    : `Price per ${unit.toLowerCase().slice(0, -1)}`
                            }
                            error={errors.price}
                        >
                            <Input
                                inputMode="decimal"
                                placeholder="0.00"
                                value={form.data.price}
                                onChange={(event) => form.setData('price', event.target.value)}
                            />
                        </Field>
                        {form.data.pricing !== 'flat' && (
                            <Field label={unit} error={errors.quantity}>
                                <Input
                                    type="number"
                                    min={1}
                                    value={form.data.quantity}
                                    onChange={(event) => form.setData('quantity', Number(event.target.value))}
                                />
                            </Field>
                        )}
                        <Field
                            label="Support hours included each month"
                            error={errors.included_hours}
                            hint="Time logged past these bills at your hourly rate."
                        >
                            <Input
                                inputMode="decimal"
                                value={form.data.included_hours}
                                onChange={(event) => form.setData('included_hours', event.target.value)}
                            />
                        </Field>
                    </div>
                </Panel>
                <Panel
                    title="Add-ons"
                    description="Fixed monthly charges on the same invoice, such as backup storage or software seats."
                >
                    <LinesEditor
                        lines={form.data.lines}
                        errors={errors}
                        onChange={(lines) => form.setData('lines', lines)}
                    />
                </Panel>
                <Panel title="Dates">
                    <div className="grid gap-4 md:grid-cols-2">
                        <Field
                            label="Starts"
                            error={errors.starts_on}
                            hint={
                                agreement && agreement.billed_count > 0
                                    ? 'It has billed, so the start stays.'
                                    : 'Each month bills on this day.'
                            }
                        >
                            <Input
                                type="date"
                                disabled={!!agreement && agreement.billed_count > 0}
                                value={form.data.starts_on}
                                onChange={(event) => form.setData('starts_on', event.target.value)}
                            />
                        </Field>
                        <Field label="Ends" error={errors.ends_on} hint="Leave empty to run month to month.">
                            <Input
                                type="date"
                                value={form.data.ends_on}
                                onChange={(event) => form.setData('ends_on', event.target.value)}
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
                </Panel>
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <span className="text-base font-semibold text-foreground">
                        {formatMoney(total)} a month
                        {Number(form.data.included_hours) > 0 && (
                            <span className="ml-2 text-sm font-normal text-muted-foreground">
                                with {hours(form.data.included_hours)} included
                            </span>
                        )}
                    </span>
                    <Button type="submit" disabled={form.processing}>
                        {agreement ? 'Save changes' : 'Start agreement'}
                    </Button>
                </div>
            </form>
        </AppLayout>
    );
}
