import { useForm } from '@inertiajs/react';
import { useState } from 'react';

import { Badge, Button, Checkbox, Field, Input, Panel, Select, Textarea } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

import { hours, type Plan, planPriceLabel, type Pricing, pricingOptions } from './shared';

type PlanRow = Plan & { agreements: number };

function PlanForm({ plan, onDone }: { plan?: PlanRow; onDone: () => void }) {
    const form = useForm({
        name: plan?.name ?? '',
        description: plan?.description ?? '',
        pricing: plan?.pricing ?? ('per_user' as Pricing),
        price: plan?.price ?? '',
        included_hours: plan?.included_hours ?? '0',
        active: plan?.active ?? true,
    });
    const submit = (event: React.FormEvent) => {
        event.preventDefault();
        const done = { preserveScroll: true, onSuccess: onDone };
        if (plan) {
            form.put(`/settings/agreements/plans/${plan.id}`, done);
        } else {
            form.post('/settings/agreements/plans', done);
        }
    };

    return (
        <form className="space-y-3 rounded-lg border p-4" onSubmit={submit}>
            <div className="grid gap-3 sm:grid-cols-2">
                <Field label="Name" error={form.errors.name}>
                    <Input value={form.data.name} onChange={(event) => form.setData('name', event.target.value)} />
                </Field>
                <Field label="Pricing" error={form.errors.pricing}>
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
                    label={form.data.pricing === 'flat' ? 'Monthly price' : 'Monthly price each'}
                    error={form.errors.price}
                >
                    <Input
                        inputMode="decimal"
                        placeholder="0.00"
                        value={form.data.price}
                        onChange={(event) => form.setData('price', event.target.value)}
                    />
                </Field>
                <Field label="Support hours included each month" error={form.errors.included_hours}>
                    <Input
                        inputMode="decimal"
                        value={form.data.included_hours}
                        onChange={(event) => form.setData('included_hours', event.target.value)}
                    />
                </Field>
            </div>
            <Field label="What it covers" error={form.errors.description} hint="For proposals and your own reference.">
                <Textarea
                    rows={3}
                    value={form.data.description}
                    onChange={(event) => form.setData('description', event.target.value)}
                />
            </Field>
            <label className="flex items-center gap-2 text-sm text-foreground">
                <Checkbox
                    checked={form.data.active}
                    onChange={(event) => form.setData('active', event.target.checked)}
                />
                Offer it for new agreements
            </label>
            <div className="flex gap-2">
                <Button type="submit" size="sm" disabled={form.processing}>
                    {plan ? 'Save' : 'Add plan'}
                </Button>
                <Button type="button" size="sm" variant="ghost" onClick={onDone}>
                    Cancel
                </Button>
            </div>
        </form>
    );
}

export default function AgreementPlans({ plans }: { plans: PlanRow[] }) {
    const [editing, setEditing] = useState<number | 'new' | null>(plans.length === 0 ? 'new' : null);

    return (
        <SettingsLayout
            title="Agreement plans"
            description="The monthly plans you sell. A client's agreement copies a plan's terms, so changing a plan here never changes an agreement already started."
        >
            <Panel
                title="Plans"
                actions={
                    editing !== 'new' && (
                        <Button size="sm" variant="outline" onClick={() => setEditing('new')}>
                            Add a plan
                        </Button>
                    )
                }
            >
                <div className="space-y-3">
                    {editing === 'new' && <PlanForm onDone={() => setEditing(null)} />}
                    {plans.map((plan) =>
                        editing === plan.id ? (
                            <PlanForm key={plan.id} plan={plan} onDone={() => setEditing(null)} />
                        ) : (
                            <div
                                key={plan.id}
                                className="flex flex-wrap items-start justify-between gap-3 rounded-lg border p-4"
                            >
                                <div className="min-w-0">
                                    <div className="flex flex-wrap items-center gap-2 font-medium text-foreground">
                                        {plan.name}
                                        {!plan.active && <Badge tone="neutral">Not offered</Badge>}
                                    </div>
                                    <div className="text-sm text-muted-foreground">
                                        {planPriceLabel(plan)}
                                        {Number(plan.included_hours) > 0 && `, ${hours(plan.included_hours)} included`}
                                        {' · '}
                                        {plan.agreements} active {plan.agreements === 1 ? 'agreement' : 'agreements'}
                                    </div>
                                    {plan.description && (
                                        <p className="mt-1 text-sm whitespace-pre-line text-muted-foreground">
                                            {plan.description}
                                        </p>
                                    )}
                                </div>
                                <div className="flex gap-2">
                                    {plan.active && (
                                        <a
                                            href={`/agreements/create?plan=${plan.id}`}
                                            className="inline-flex h-8 items-center rounded-md px-3 text-sm text-primary hover:bg-accent"
                                        >
                                            Start an agreement
                                        </a>
                                    )}
                                    <Button size="sm" variant="outline" onClick={() => setEditing(plan.id)}>
                                        Edit
                                    </Button>
                                </div>
                            </div>
                        ),
                    )}
                </div>
            </Panel>
        </SettingsLayout>
    );
}
