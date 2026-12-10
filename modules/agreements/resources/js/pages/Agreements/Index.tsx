import { Link } from '@inertiajs/react';
import { Building2, Eye } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';
import type { ListState } from '@/types';

import { type AgreementRow, HoursMeter, priceLabel, StatusBadge } from './shared';

interface Props {
    agreements: AgreementRow[];
    list: ListState;
    monthly_revenue: string;
    can_manage: boolean;
}

export default function AgreementsIndex({ agreements, list, monthly_revenue, can_manage }: Props) {
    const columns: Column<AgreementRow>[] = [
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            cell: (agreement) => (
                <div>
                    <Link
                        href={`/agreements/${agreement.id}`}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {agreement.client?.name}
                    </Link>
                    {list.filters.status === '' && (
                        <div className="mt-1">
                            <StatusBadge status={agreement.status} />
                        </div>
                    )}
                </div>
            ),
        },
        {
            key: 'name',
            header: 'Plan',
            sort: 'name',
            cell: (agreement) => (
                <div>
                    <div className="text-foreground">{agreement.name}</div>
                    <div className="text-xs text-muted-foreground">{priceLabel(agreement)}</div>
                </div>
            ),
        },
        {
            key: 'monthly',
            header: 'Monthly',
            align: 'right',
            cell: (agreement) => formatMoney(agreement.monthly_amount),
        },
        {
            key: 'hours',
            header: 'Hours this month',
            hideOnPhones: true,
            cell: (agreement) => <HoursMeter usage={agreement.usage} included={agreement.included_hours} />,
        },
        {
            key: 'next_bill',
            header: 'Next bill',
            sort: 'next_bill',
            hideOnPhones: true,
            cell: (agreement) =>
                agreement.next_bill_on ? (
                    <span className="whitespace-nowrap">{formatDate(agreement.next_bill_on)}</span>
                ) : (
                    <span className="text-muted-foreground">None</span>
                ),
        },
    ];

    return (
        <AppLayout title="Agreements">
            <PageHeader
                title="Agreements"
                description={
                    <>
                        Each client's monthly plan. Active agreements bill{' '}
                        <span className="font-medium text-foreground">{formatMoney(monthly_revenue)}</span> a month
                        before covered hours.
                    </>
                }
                actions={
                    can_manage && (
                        <>
                            <ButtonLink variant="outline" href="/settings/agreements">
                                Plans
                            </ButtonLink>
                            <ButtonLink href="/agreements/create">New agreement</ButtonLink>
                        </>
                    )
                }
            />
            <DataTable
                list={list}
                rows={agreements}
                columns={columns}
                rowKey={(agreement) => agreement.id}
                empty="No active agreements. Start one from a plan when a client signs."
                rowActions={(agreement) => [
                    { label: 'Open', icon: Eye, href: `/agreements/${agreement.id}` },
                    agreement.client && {
                        label: 'Go to client',
                        icon: Building2,
                        href: `/clients/${agreement.client.id}`,
                    },
                ]}
            />
        </AppLayout>
    );
}
