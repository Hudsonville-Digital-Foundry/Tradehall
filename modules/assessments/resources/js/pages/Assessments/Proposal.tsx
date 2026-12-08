import { useForm } from '@inertiajs/react';

import { Button, ButtonLink, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';

import { type AssessmentRow, FindingCounts } from './shared';

type Pricing = 'flat' | 'per_user' | 'per_device';

interface Plan {
    id: number;
    name: string;
    description: string | null;
    pricing: Pricing;
    price: string;
    included_hours: string;
}

interface Props {
    assessment: AssessmentRow;
    plans: Plan[];
    quantities: Record<Pricing, number>;
    title: string;
    expires_on: string;
    proposal_id: number | null;
}

interface LineInput {
    description: string;
    quantity: string;
    unit_price: string;
}

export default function AssessmentProposal({ assessment, plans, quantities, title, expires_on, proposal_id }: Props) {
    const first = plans[0];
    const form = useForm({
        title,
        intro: '',
        plan_id: (first?.id ?? null) as number | null,
        quantity: first ? quantities[first.pricing] : 1,
        expires_on,
        lines: [
            { description: 'Onboarding: fix the findings and set up monitoring', quantity: '1', unit_price: '' },
        ] as LineInput[],
    });
    const plan = plans.find((p) => p.id === form.data.plan_id);
    const setLine = (index: number, patch: Partial<LineInput>) =>
        form.setData(
            'lines',
            form.data.lines.map((line, i) => (i === index ? { ...line, ...patch } : line)),
        );
    const errors = form.errors as Record<string, string>;
    const monthly = plan ? Number(plan.price) * (plan.pricing === 'flat' ? 1 : form.data.quantity || 0) : 0;
    const oneTime = form.data.lines.reduce(
        (sum, line) => sum + Number(line.quantity || 0) * Number(line.unit_price || 0),
        0,
    );

    return (
        <AppLayout title="Proposal from checkup">
            <PageHeader
                title="Proposal from checkup"
                description={
                    <span className="flex flex-wrap items-center gap-2">
                        {assessment.company}: <FindingCounts counts={assessment.counts} />
                    </span>
                }
                actions={
                    <ButtonLink variant="ghost" href={`/checkups/${assessment.id}`}>
                        Back to the checkup
                    </ButtonLink>
                }
            />
            {proposal_id && (
                <p className="mb-4 rounded-md border border-warning bg-warning/10 p-3 text-sm text-foreground">
                    This checkup already has a proposal. Writing another links the checkup to the new one instead.
                </p>
            )}
            <form
                className="grid grid-cols-1 gap-6 lg:grid-cols-3"
                onSubmit={(event) => {
                    event.preventDefault();
                    form.transform((data) => ({
                        ...data,
                        lines: data.lines.filter((line) => line.description.trim() !== '' || line.unit_price !== ''),
                    }));
                    form.post(`/checkups/${assessment.id}/proposal`);
                }}
            >
                <div className="space-y-6 lg:col-span-2">
                    <Panel
                        title="The proposal"
                        description="The findings, insurance readiness, and plan are written in for you. You can edit everything before sending."
                    >
                        <div className="space-y-4">
                            <Field label="Title" error={errors.title}>
                                <Input
                                    value={form.data.title}
                                    onChange={(event) => form.setData('title', event.target.value)}
                                />
                            </Field>
                            <Field
                                label="Opening"
                                error={errors.intro}
                                hint="Optional. A few words to the owner, above the findings."
                            >
                                <Textarea
                                    rows={3}
                                    value={form.data.intro}
                                    onChange={(event) => form.setData('intro', event.target.value)}
                                />
                            </Field>
                            <Field label="Answer by" error={errors.expires_on}>
                                <Input
                                    type="date"
                                    className="w-48"
                                    value={form.data.expires_on}
                                    onChange={(event) => form.setData('expires_on', event.target.value)}
                                />
                            </Field>
                        </div>
                    </Panel>
                    <Panel
                        title="One-time work"
                        description="Invoiced when the client accepts. Leave it empty to sell only the plan."
                    >
                        <div className="space-y-3">
                            {form.data.lines.map((line, i) => (
                                <div key={i} className="grid grid-cols-6 items-start gap-2">
                                    <div className="col-span-6 sm:col-span-3">
                                        <Field label="Description" error={errors[`lines.${i}.description`]}>
                                            <Input
                                                value={line.description}
                                                onChange={(event) => setLine(i, { description: event.target.value })}
                                            />
                                        </Field>
                                    </div>
                                    <div className="col-span-2 sm:col-span-1">
                                        <Field label="Quantity" error={errors[`lines.${i}.quantity`]}>
                                            <Input
                                                inputMode="decimal"
                                                value={line.quantity}
                                                onChange={(event) => setLine(i, { quantity: event.target.value })}
                                            />
                                        </Field>
                                    </div>
                                    <div className="col-span-3 sm:col-span-1">
                                        <Field label="Price" error={errors[`lines.${i}.unit_price`]}>
                                            <Input
                                                inputMode="decimal"
                                                placeholder="0.00"
                                                value={line.unit_price}
                                                onChange={(event) => setLine(i, { unit_price: event.target.value })}
                                            />
                                        </Field>
                                    </div>
                                    <div className="col-span-1 field-offset">
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            aria-label="Remove line"
                                            onClick={() =>
                                                form.setData(
                                                    'lines',
                                                    form.data.lines.filter((_, j) => j !== i),
                                                )
                                            }
                                        >
                                            ×
                                        </Button>
                                    </div>
                                </div>
                            ))}
                            <Button
                                type="button"
                                size="sm"
                                variant="outline"
                                onClick={() =>
                                    form.setData('lines', [
                                        ...form.data.lines,
                                        { description: '', quantity: '1', unit_price: '' },
                                    ])
                                }
                            >
                                Add a line
                            </Button>
                        </div>
                    </Panel>
                </div>
                <div className="space-y-6">
                    <Panel title="Ongoing plan" description="Starts as an agreement the day the client accepts.">
                        {plans.length === 0 ? (
                            <p className="text-sm text-muted-foreground">
                                No plans yet. Add one under Settings &gt; Agreement plans to offer it here.
                            </p>
                        ) : (
                            <div className="space-y-4">
                                <Field label="Plan" error={errors.plan_id}>
                                    <Select
                                        value={form.data.plan_id ?? ''}
                                        onChange={(event) => {
                                            const id = event.target.value ? Number(event.target.value) : null;
                                            const chosen = plans.find((p) => p.id === id);
                                            form.setData((data) => ({
                                                ...data,
                                                plan_id: id,
                                                quantity: chosen ? quantities[chosen.pricing] : data.quantity,
                                            }));
                                        }}
                                    >
                                        <option value="">No plan</option>
                                        {plans.map((p) => (
                                            <option key={p.id} value={p.id}>
                                                {p.name}
                                            </option>
                                        ))}
                                    </Select>
                                </Field>
                                {plan && plan.pricing !== 'flat' && (
                                    <Field
                                        label={plan.pricing === 'per_user' ? 'Users' : 'Devices'}
                                        error={errors.quantity}
                                        hint="From the checkup's head count."
                                    >
                                        <Input
                                            type="number"
                                            min={1}
                                            className="w-32"
                                            value={form.data.quantity}
                                            onChange={(event) => form.setData('quantity', Number(event.target.value))}
                                        />
                                    </Field>
                                )}
                                {plan && (
                                    <p className="text-sm text-muted-foreground">
                                        {formatMoney(monthly)} a month
                                        {Number(plan.included_hours) > 0 &&
                                            `, ${Number(plan.included_hours)} hours included`}
                                    </p>
                                )}
                            </div>
                        )}
                    </Panel>
                    <Panel title="Totals">
                        <dl className="space-y-1 text-sm">
                            <div className="flex justify-between">
                                <dt className="text-muted-foreground">On acceptance</dt>
                                <dd>{formatMoney(oneTime)}</dd>
                            </div>
                            <div className="flex justify-between">
                                <dt className="text-muted-foreground">Each month</dt>
                                <dd>{formatMoney(monthly)}</dd>
                            </div>
                        </dl>
                        <Button type="submit" className="mt-4 w-full" disabled={form.processing}>
                            Draft the proposal
                        </Button>
                        {assessment.client_id === null && (
                            <p className="mt-2 text-xs text-muted-foreground">
                                The lead gets a client record so the proposal can go to them. It stays a lead until they
                                accept.
                            </p>
                        )}
                    </Panel>
                </div>
            </form>
        </AppLayout>
    );
}
