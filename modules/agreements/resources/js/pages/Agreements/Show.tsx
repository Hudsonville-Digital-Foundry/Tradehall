import { Link, useForm } from '@inertiajs/react';
import { useState } from 'react';

import Markdown from '@/components/Markdown';
import { Button, ButtonLink, Cell, Field, Input, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import { type AgreementRow, type Bill, hours, HoursMeter, priceLabel, StatusBadge } from './shared';

interface Props {
    agreement: AgreementRow & {
        notes_html: string;
        lines: { id: number; description: string; quantity: string; unit_price: string }[];
    };
    bills: Bill[];
    can_manage: boolean;
    today: string;
}

function Detail({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div>
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="mt-0.5 text-sm text-foreground">{children}</dd>
        </div>
    );
}

export default function AgreementShow({ agreement, bills, can_manage, today }: Props) {
    const [ending, setEnding] = useState(false);
    const end = useForm({ ends_on: agreement.ends_on ?? today });

    return (
        <AppLayout title={`${agreement.client?.name}: ${agreement.name}`}>
            <PageHeader
                title={agreement.name}
                description={
                    <>
                        <Link href={`/clients/${agreement.client_id}`} className="text-primary hover:underline">
                            {agreement.client?.name}
                        </Link>{' '}
                        · <StatusBadge status={agreement.status} />
                    </>
                }
                actions={
                    can_manage && (
                        <>
                            <ButtonLink variant="outline" href={`/agreements/${agreement.id}/edit`}>
                                Edit
                            </ButtonLink>
                            {agreement.status !== 'ended' && (
                                <Button variant="ghost" onClick={() => setEnding(!ending)}>
                                    {agreement.ends_on ? 'Change end date' : 'End agreement'}
                                </Button>
                            )}
                        </>
                    )
                }
            />
            {ending && (
                <Panel className="mb-6" title="End this agreement">
                    <form
                        className="flex flex-wrap items-start gap-3"
                        onSubmit={(event) => {
                            event.preventDefault();
                            end.post(`/agreements/${agreement.id}/ending`, { onSuccess: () => setEnding(false) });
                        }}
                    >
                        <div className="max-w-sm">
                            <Field
                                label="Last day it covers"
                                error={end.errors.ends_on}
                                hint="No month that starts after this day is billed. Hours logged after the last bill stay unbilled for you to invoice."
                            >
                                <Input
                                    type="date"
                                    className="w-48"
                                    value={end.data.ends_on}
                                    onChange={(event) => end.setData('ends_on', event.target.value)}
                                />
                            </Field>
                        </div>
                        <Button type="submit" disabled={end.processing} className="sm:field-offset">
                            Save end date
                        </Button>
                    </form>
                </Panel>
            )}
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <Panel title="Terms" className="lg:col-span-2">
                    <dl className="grid grid-cols-2 gap-4 sm:grid-cols-3">
                        <Detail label="Plan">{priceLabel(agreement)}</Detail>
                        <Detail label="Each month">{formatMoney(agreement.monthly_amount)}</Detail>
                        <Detail label="Hours included">{hours(agreement.included_hours)}</Detail>
                        <Detail label="Started">{formatDate(agreement.starts_on)}</Detail>
                        <Detail label="Ends">
                            {agreement.ends_on ? formatDate(agreement.ends_on) : 'Month to month'}
                        </Detail>
                        <Detail label="Next bill">
                            {agreement.next_bill_on ? formatDate(agreement.next_bill_on) : 'None'}
                        </Detail>
                    </dl>
                    {agreement.lines.length > 0 && (
                        <div className="mt-6">
                            <h3 className="mb-2 text-xs font-medium tracking-wide text-muted-foreground uppercase">
                                Add-ons
                            </h3>
                            <ul className="divide-y text-sm">
                                {agreement.lines.map((line) => (
                                    <li key={line.id} className="flex justify-between gap-3 py-2">
                                        <span className="text-foreground">
                                            {line.description}
                                            {Number(line.quantity) !== 1 && (
                                                <span className="text-muted-foreground">
                                                    {' '}
                                                    × {Number(line.quantity)}
                                                </span>
                                            )}
                                        </span>
                                        <span>{formatMoney(Number(line.quantity) * Number(line.unit_price))}</span>
                                    </li>
                                ))}
                            </ul>
                        </div>
                    )}
                    {agreement.notes_html && (
                        <Markdown html={agreement.notes_html} className="mt-6 text-muted-foreground" />
                    )}
                </Panel>
                <Panel title="This month" description="Support time logged and not billed yet.">
                    <HoursMeter usage={agreement.usage} included={agreement.included_hours} />
                    <p className="mt-3 text-sm text-muted-foreground">
                        The next bill covers up to {hours(agreement.included_hours)} and bills the rest at the hourly
                        rate.
                    </p>
                    <Link
                        href={`/clients/${agreement.client_id}/time`}
                        className="mt-3 inline-block text-sm text-primary hover:underline"
                    >
                        Log time
                    </Link>
                </Panel>
            </div>
            <Panel title="Billed months" className="mt-6">
                <Table
                    headers={['Month', 'Plan and add-ons', 'Hours', 'Covered', 'Invoice']}
                    hideOnPhones={[3, 4]}
                    empty="Nothing billed yet. The first month bills on the start date."
                >
                    {bills.map((bill) => (
                        <tr key={bill.id}>
                            <Cell>
                                {formatDate(bill.period_start)} to {formatDate(bill.period_end)}
                            </Cell>
                            <Cell>{formatMoney(bill.amount)}</Cell>
                            <Cell>{Number(bill.hours_used)}</Cell>
                            <Cell>
                                {Number(bill.hours_covered)}
                                {Number(bill.credit) > 0 && (
                                    <span className="text-muted-foreground"> ({formatMoney(bill.credit)})</span>
                                )}
                            </Cell>
                            <Cell>
                                {bill.invoice_id ? (
                                    <Link
                                        href={`/invoices/${bill.invoice_id}`}
                                        className="text-primary hover:underline"
                                    >
                                        {bill.invoice_number}
                                    </Link>
                                ) : (
                                    <span className="text-muted-foreground">None</span>
                                )}
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
