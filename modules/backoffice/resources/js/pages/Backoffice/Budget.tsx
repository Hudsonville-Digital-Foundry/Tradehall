import { Link } from '@inertiajs/react';
import { useState } from 'react';

import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';

import { ActualsChart } from './ActualsChart';
import {
    BackofficeTabs,
    type BankSummary,
    categoryLabels,
    ChargeCell,
    type CostRow,
    monthLabel,
    priceOf,
} from './shared';

interface Summary {
    run_rate: string;
    overhead: string;
    pass_through: string;
    committed: string;
    monthly_recurring_revenue: string;
    recurring_invoices: string;
    agreements: string;
    net: string;
    revenue_goal: string;
    goal_progress: number;
    categories: { category: string; monthly: string }[];
    counts: Record<string, number>;
}

interface Month {
    month: string;
    running: string;
    committed: string;
    revenue: string;
    net: string;
}

interface Props {
    summary: Summary;
    forecast: Month[];
    upcoming: CostRow[];
    company: { id: number; name: string } | null;
    can_manage: boolean;
    empty: boolean;
    bank: BankSummary | null;
}

function Stat({ label, value, detail, tone }: { label: string; value: string; detail?: string; tone?: 'bad' }) {
    return (
        <div className="rounded-lg border bg-card p-4">
            <div className="text-xs text-muted-foreground">{label}</div>
            <div
                className={`mt-1 text-2xl font-semibold tabular-nums ${tone === 'bad' ? 'text-destructive' : 'text-foreground'}`}
            >
                {value}
            </div>
            {detail && <div className="mt-1 text-xs text-muted-foreground">{detail}</div>}
        </div>
    );
}

/** Each month's costs as bars, Running below and Proposed or Planned on top, against revenue. */
function ForecastChart({ months }: { months: Month[] }) {
    const [hover, setHover] = useState<number | null>(null);
    const values = months.flatMap((m) => [Number(m.committed), Number(m.revenue)]);
    const top = Math.max(...values, 1) * 1.1;
    const height = 180;
    const y = (value: number) => height - (value / top) * height;
    const revenue = Number(months[0]?.revenue ?? 0);
    const shown = hover === null ? null : months[hover];

    return (
        <div>
            <div className="mb-3 flex flex-wrap items-center gap-4 text-xs text-muted-foreground">
                <span className="flex items-center gap-1.5">
                    <span className="inline-block size-2.5 rounded-sm bg-primary" /> Running
                </span>
                <span className="flex items-center gap-1.5">
                    <span className="inline-block size-2.5 rounded-sm bg-primary/35" /> Proposed and planned
                </span>
                <span className="flex items-center gap-1.5">
                    <span className="inline-block h-0.5 w-4 bg-foreground" /> Recurring revenue today
                </span>
            </div>
            <div className="relative" style={{ height }} onMouseLeave={() => setHover(null)}>
                <div className="absolute inset-x-0 bottom-0 border-t border-border" />
                {revenue > 0 && (
                    <div
                        className="pointer-events-none absolute inset-x-0 border-t-2 border-foreground"
                        style={{ top: y(revenue) }}
                    >
                        <span className="absolute right-0 -translate-y-full pb-0.5 text-xs text-foreground">
                            {formatMoney(revenue)}
                        </span>
                    </div>
                )}
                <div className="absolute inset-0 flex items-end gap-0.5">
                    {months.map((m, i) => {
                        const running = Number(m.running);
                        const extra = Math.max(Number(m.committed) - running, 0);
                        return (
                            <div
                                key={m.month}
                                className="flex h-full flex-1 flex-col justify-end"
                                onMouseEnter={() => setHover(i)}
                                role="img"
                                aria-label={`${monthLabel(m.month, true)}: ${formatMoney(m.committed)} in costs`}
                            >
                                {extra > 0 && (
                                    <div
                                        className={`rounded-t bg-primary/35 ${hover === i ? 'opacity-80' : ''}`}
                                        style={{ height: (extra / top) * height, marginBottom: running > 0 ? 2 : 0 }}
                                    />
                                )}
                                {running > 0 && (
                                    <div
                                        className={`bg-primary ${extra > 0 ? '' : 'rounded-t'} ${hover === i ? 'opacity-80' : ''}`}
                                        style={{ height: (running / top) * height }}
                                    />
                                )}
                            </div>
                        );
                    })}
                </div>
                {shown && hover !== null && (
                    <div
                        className="pointer-events-none absolute top-0 z-10 w-52 rounded-md border bg-popover p-2 text-xs text-popover-foreground shadow-md"
                        style={{
                            left: `min(calc(${((hover + 0.5) / months.length) * 100}% + 8px), calc(100% - 13rem))`,
                        }}
                    >
                        <div className="mb-1 font-medium">{monthLabel(shown.month, true)}</div>
                        <Row label="Running" value={shown.running} />
                        <Row label="With proposed and planned" value={shown.committed} />
                        <Row label="Recurring revenue" value={shown.revenue} />
                        <Row label="Net" value={shown.net} />
                    </div>
                )}
            </div>
            <div className="mt-1 flex gap-0.5 text-[10px] text-muted-foreground">
                {months.map((m, i) => (
                    <div key={m.month} className="flex-1 text-center">
                        {i % 3 === 0 ? monthLabel(m.month) : ''}
                    </div>
                ))}
            </div>
        </div>
    );
}

function Row({ label, value }: { label: string; value: string }) {
    return (
        <div className="flex justify-between gap-2">
            <span className="text-muted-foreground">{label}</span>
            <span className="tabular-nums">{formatMoney(value)}</span>
        </div>
    );
}

export default function Budget({ summary, forecast, upcoming, company, can_manage, empty, bank }: Props) {
    const negative = Number(summary.net) < 0;
    const goal = Number(summary.revenue_goal);

    return (
        <AppLayout title="Back office">
            <PageHeader
                title="Back office"
                description="Your own business: what it pays for each month and year, and how that compares with recurring revenue."
                actions={
                    can_manage && (
                        <div className="flex gap-2">
                            <ButtonLink href="/backoffice/imports/create" variant="outline">
                                Import
                            </ButtonLink>
                            <ButtonLink href="/backoffice/costs/create">New cost</ButtonLink>
                        </div>
                    )
                }
            />
            <BackofficeTabs current="/backoffice" />
            {empty ? (
                <Panel>
                    <p className="text-sm text-muted-foreground">
                        No costs yet. Import your budget spreadsheet, or add your hosting, domains, phone, and software
                        one at a time.
                    </p>
                </Panel>
            ) : (
                <div className="space-y-6">
                    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                        <Stat
                            label="Monthly costs"
                            value={formatMoney(summary.run_rate)}
                            detail={`${formatMoney(summary.overhead)} overhead, ${formatMoney(summary.pass_through)} for clients`}
                        />
                        <Stat
                            label="With proposed and planned"
                            value={formatMoney(summary.committed)}
                            detail={`${summary.counts.proposed ?? 0} proposed, ${summary.counts.planned ?? 0} planned`}
                        />
                        <Stat
                            label="Recurring revenue"
                            value={formatMoney(summary.monthly_recurring_revenue)}
                            detail={`${formatMoney(summary.agreements)} agreements, ${formatMoney(summary.recurring_invoices)} recurring invoices`}
                        />
                        <Stat
                            label="Net each month"
                            value={formatMoney(summary.net)}
                            detail="Recurring revenue less running costs"
                            tone={negative ? 'bad' : undefined}
                        />
                    </div>
                    {bank && (
                        <Panel
                            title="Budget against the bank"
                            description="Running costs due each month against the charges marked business. Personal and ignored charges are left out."
                            actions={
                                <Link href="/backoffice/bank" className="text-sm text-primary hover:underline">
                                    {bank.waiting > 0 ? `${bank.waiting} charges to review` : 'Bank'}
                                </Link>
                            }
                        >
                            <div className="mb-4 flex flex-wrap gap-x-8 gap-y-2 text-sm">
                                <div>
                                    <div className="text-xs text-muted-foreground">Bank balance</div>
                                    <div className="text-lg font-semibold tabular-nums">{formatMoney(bank.cash)}</div>
                                </div>
                                {bank.stripe && (
                                    <div>
                                        <div className="text-xs text-muted-foreground">Stripe balance</div>
                                        <div className="text-lg font-semibold tabular-nums">
                                            {formatMoney(bank.stripe.available)}
                                            <span className="ml-1 text-xs font-normal text-muted-foreground">
                                                + {formatMoney(bank.stripe.pending)} pending
                                            </span>
                                        </div>
                                    </div>
                                )}
                            </div>
                            <ActualsChart months={bank.actuals} />
                        </Panel>
                    )}
                    {goal > 0 && (
                        <Panel
                            title="Revenue goal"
                            description={`${formatMoney(summary.monthly_recurring_revenue)} of ${formatMoney(goal)} a month in recurring revenue.`}
                            actions={
                                can_manage && (
                                    <Link href="/settings/backoffice" className="text-sm text-primary hover:underline">
                                        Change
                                    </Link>
                                )
                            }
                        >
                            <div
                                className="h-2.5 overflow-hidden rounded-full bg-muted"
                                role="progressbar"
                                aria-valuenow={summary.goal_progress}
                                aria-valuemin={0}
                                aria-valuemax={100}
                                aria-label="Revenue goal"
                            >
                                <div
                                    className="h-full rounded-full bg-primary"
                                    style={{ width: `${Math.min(summary.goal_progress, 100)}%` }}
                                />
                            </div>
                            <p className="mt-2 text-sm text-muted-foreground">
                                {summary.goal_progress}% of the way there.
                            </p>
                        </Panel>
                    )}
                    <Panel
                        title="Costs by month, next 24 months"
                        description="Cash basis: yearly renewals land in their month. Deferred and cut costs are left out, and revenue stays at today's level."
                    >
                        <ForecastChart months={forecast} />
                        <details className="mt-4 text-sm">
                            <summary className="cursor-pointer text-muted-foreground">Show as a table</summary>
                            <div className="mt-2">
                                <Table headers={['Month', 'Running', 'With planned', 'Revenue', 'Net']}>
                                    {forecast.map((m) => (
                                        <tr key={m.month}>
                                            <Cell>{monthLabel(m.month, true)}</Cell>
                                            <Cell className="tabular-nums">{formatMoney(m.running)}</Cell>
                                            <Cell className="tabular-nums">{formatMoney(m.committed)}</Cell>
                                            <Cell className="tabular-nums">{formatMoney(m.revenue)}</Cell>
                                            <Cell
                                                className={`tabular-nums ${Number(m.net) < 0 ? 'text-destructive' : ''}`}
                                            >
                                                {formatMoney(m.net)}
                                            </Cell>
                                        </tr>
                                    ))}
                                </Table>
                            </div>
                        </details>
                    </Panel>
                    <div className="grid gap-6 lg:grid-cols-2">
                        <Panel
                            title="Coming up"
                            description="Yearly renewals and one-time charges in the next 60 days."
                        >
                            <Table headers={['Cost', 'Amount', 'Charged']} empty="Nothing due in the next 60 days.">
                                {upcoming.map((cost) => (
                                    <tr key={cost.id}>
                                        <Cell>
                                            <Link href={cost.path} className="font-medium text-primary hover:underline">
                                                {cost.name}
                                            </Link>
                                            {cost.account && (
                                                <div className="text-xs text-muted-foreground">{cost.account}</div>
                                            )}
                                        </Cell>
                                        <Cell className="tabular-nums">{priceOf(cost)}</Cell>
                                        <Cell>
                                            <ChargeCell cost={cost} />
                                        </Cell>
                                    </tr>
                                ))}
                            </Table>
                        </Panel>
                        <Panel
                            title="Running costs by category"
                            description="A month, with yearly costs spread over twelve."
                        >
                            <Table headers={['Category', 'Monthly']} empty="No running costs.">
                                {summary.categories.map((row) => (
                                    <tr key={row.category}>
                                        <Cell>{categoryLabels[row.category] ?? row.category}</Cell>
                                        <Cell className="tabular-nums">{formatMoney(row.monthly)}</Cell>
                                    </tr>
                                ))}
                            </Table>
                        </Panel>
                    </div>
                </div>
            )}
            <div className="mt-6">
                <Panel
                    title="Your equipment and domains"
                    description="They live under the client record that stands for your business, like any client's."
                >
                    {company ? (
                        <div className="flex flex-wrap gap-4 text-sm">
                            <Link href={`/clients/${company.id}`} className="text-primary hover:underline">
                                {company.name}
                            </Link>
                            <Link href={`/clients/${company.id}/assets`} className="text-primary hover:underline">
                                Equipment
                            </Link>
                            <Link href={`/clients/${company.id}/domains`} className="text-primary hover:underline">
                                Domains
                            </Link>
                        </div>
                    ) : (
                        <p className="text-sm text-muted-foreground">
                            Pick your business's client record in{' '}
                            <Link href="/settings/backoffice" className="text-primary hover:underline">
                                Settings, Back office
                            </Link>{' '}
                            to link its equipment and domains here.
                        </p>
                    )}
                </Panel>
            </div>
        </AppLayout>
    );
}
