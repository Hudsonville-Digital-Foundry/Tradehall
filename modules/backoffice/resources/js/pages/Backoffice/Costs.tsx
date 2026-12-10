import { Link } from '@inertiajs/react';
import { Building2, Pencil, Wallet } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';
import type { ListState } from '@/types';

import { BackofficeTabs, categoryLabels, ChargeCell, type CostRow, kindLabels, priceOf, StatusBadge } from './shared';

interface Props {
    costs: CostRow[];
    list: ListState;
    can_manage: boolean;
}

export default function Costs({ costs, list, can_manage }: Props) {
    const due = list.filters.due === 'soon';
    const monthly = costs
        .filter((cost) => cost.status === 'running')
        .reduce((total, cost) => total + Number(cost.monthly_amount), 0);

    const columns: Column<CostRow>[] = [
        {
            key: 'name',
            header: 'Cost',
            sort: 'name',
            cell: (cost) => (
                <div>
                    {can_manage ? (
                        <Link
                            href={cost.path}
                            className="font-medium text-foreground hover:text-primary hover:underline"
                        >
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
                </div>
            ),
        },
        {
            key: 'amount',
            header: 'Amount',
            sort: 'amount',
            sortFirst: 'desc',
            className: 'tabular-nums',
            cell: (cost) => (
                <div>
                    {priceOf(cost)}
                    {cost.cadence === 'yearly' && (
                        <div className="text-xs text-muted-foreground">{formatMoney(cost.monthly_amount)}/mo</div>
                    )}
                </div>
            ),
        },
        {
            key: 'status',
            header: 'Status',
            hideOnPhones: true,
            cell: (cost) => <StatusBadge status={cost.status} />,
        },
        {
            key: 'next_charge',
            header: 'Next charge',
            sort: 'next_charge',
            hideOnPhones: true,
            cell: (cost) => <ChargeCell cost={cost} />,
        },
    ];

    return (
        <AppLayout title="Business costs">
            <PageHeader
                title={due ? 'Renewals in the next 30 days' : 'Costs'}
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
            <DataTable
                list={list}
                rows={costs}
                columns={columns}
                rowKey={(cost) => cost.id}
                toolbar={
                    <span className="text-sm text-muted-foreground">
                        Running costs shown: {formatMoney(monthly)} a month
                    </span>
                }
                empty="No costs here. Import your budget spreadsheet or add one by hand."
                rowActions={(cost) => [
                    can_manage && { label: 'Edit', icon: Pencil, href: cost.path },
                    cost.account_id && {
                        label: 'Go to account',
                        icon: Wallet,
                        href: `/backoffice/accounts/${cost.account_id}`,
                    },
                    cost.client_id && { label: 'Go to client', icon: Building2, href: `/clients/${cost.client_id}` },
                ]}
            />
        </AppLayout>
    );
}
