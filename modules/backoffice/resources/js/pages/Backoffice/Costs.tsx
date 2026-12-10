import { Link } from '@inertiajs/react';
import { useState } from 'react';

import { ButtonLink, Cell, Input, PageHeader, Panel, Select, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';

import {
    BackofficeTabs,
    categoryLabels,
    ChargeCell,
    type CostRow,
    kindLabels,
    priceOf,
    type Status,
    StatusBadge,
    statusLabels,
} from './shared';

export default function Costs({ costs, due, can_manage }: { costs: CostRow[]; due: string; can_manage: boolean }) {
    const [query, setQuery] = useState('');
    const [status, setStatus] = useState<'' | 'counted' | Status>(due === 'soon' ? '' : 'counted');
    const needle = query.trim().toLowerCase();
    const shown = [...costs]
        .sort((a, b) => a.name.localeCompare(b.name))
        .filter(
            (cost) =>
                (status === '' ||
                    (status === 'counted'
                        ? cost.status !== 'cut' && cost.status !== 'deferred'
                        : cost.status === status)) &&
                (needle === '' ||
                    [cost.name, cost.account, cost.client, categoryLabels[cost.category]]
                        .filter(Boolean)
                        .some((value) => String(value).toLowerCase().includes(needle))),
        );
    const monthly = shown
        .filter((cost) => cost.status === 'running')
        .reduce(
            (total, cost) => total + (cost.cadence === 'yearly' ? Number(cost.amount) / 12 : Number(cost.amount)),
            0,
        );

    return (
        <AppLayout title="Business costs">
            <PageHeader
                title={due === 'soon' ? 'Renewals in the next 30 days' : 'Costs'}
                description="Everything the business pays for: servers, subscriptions, domains, insurance, and one-time buys."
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
            <BackofficeTabs current="/backoffice/costs" />
            <Panel>
                <div className="mb-4 flex flex-wrap items-center gap-4">
                    <Input
                        className="max-w-xs"
                        placeholder="Filter by name, account, client"
                        value={query}
                        onChange={(event) => setQuery(event.target.value)}
                    />
                    <Select
                        className="max-w-56"
                        value={status}
                        onChange={(event) => setStatus(event.target.value as typeof status)}
                        aria-label="Status"
                    >
                        <option value="counted">In the budget</option>
                        <option value="">Every status</option>
                        {Object.entries(statusLabels).map(([value, label]) => (
                            <option key={value} value={value}>
                                {label}
                            </option>
                        ))}
                    </Select>
                    <span className="text-sm text-muted-foreground">
                        Running costs shown: {formatMoney(monthly)} a month
                    </span>
                </div>
                <Table
                    headers={['Cost', 'Amount', 'Status', 'Next charge']}
                    hideOnPhones={[3, 4]}
                    empty="No costs here. Import your budget spreadsheet or add one by hand."
                >
                    {shown.map((cost) => (
                        <tr key={cost.id}>
                            <Cell>
                                {can_manage ? (
                                    <Link href={cost.path} className="font-medium text-primary hover:underline">
                                        {cost.name}
                                    </Link>
                                ) : (
                                    <span className="font-medium">{cost.name}</span>
                                )}
                                <div className="text-xs text-muted-foreground">
                                    {[
                                        cost.account,
                                        categoryLabels[cost.category],
                                        cost.kind === 'pass_through'
                                            ? `${kindLabels.pass_through}${cost.client ? ` for ${cost.client}` : ''}`
                                            : null,
                                    ]
                                        .filter(Boolean)
                                        .join(' · ')}
                                </div>
                            </Cell>
                            <Cell className="tabular-nums">
                                {priceOf(cost)}
                                {cost.cadence === 'yearly' && (
                                    <div className="text-xs text-muted-foreground">
                                        {formatMoney(cost.monthly_amount)}/mo
                                    </div>
                                )}
                            </Cell>
                            <Cell>
                                <StatusBadge status={cost.status} />
                            </Cell>
                            <Cell>
                                <ChargeCell cost={cost} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
