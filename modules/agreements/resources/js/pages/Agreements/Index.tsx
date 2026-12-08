import { Link, router } from '@inertiajs/react';

import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import { type AgreementRow, HoursMeter, priceLabel, StatusBadge } from './shared';

interface Props {
    agreements: AgreementRow[];
    status: string;
    counts: Record<string, number>;
    monthly_revenue: string;
    can_manage: boolean;
}

export default function AgreementsIndex({ agreements, status, counts, monthly_revenue, can_manage }: Props) {
    const tabs = [
        { value: 'active', label: 'Active', count: counts.active ?? 0 },
        { value: 'upcoming', label: 'Starting soon', count: counts.upcoming ?? 0 },
        { value: 'ended', label: 'Ended', count: counts.ended ?? 0 },
        { value: 'all', label: 'All', count: undefined },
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
            <div className="mb-4 flex flex-wrap gap-2" role="tablist" aria-label="Status">
                {tabs.map((tab) => (
                    <button
                        key={tab.value}
                        type="button"
                        role="tab"
                        aria-selected={status === tab.value}
                        onClick={() => router.get('/agreements', { status: tab.value }, { preserveState: true })}
                        className={`rounded-full border px-3 py-1 text-sm ${
                            status === tab.value
                                ? 'border-primary bg-primary text-primary-foreground'
                                : 'border-border bg-card text-foreground hover:bg-accent'
                        }`}
                    >
                        {tab.label}
                        {tab.count !== undefined && <span className="ml-1.5 opacity-70">{tab.count}</span>}
                    </button>
                ))}
            </div>
            <Panel>
                <Table
                    headers={['Client', 'Plan', 'Monthly', 'Hours this month', 'Next bill']}
                    hideOnPhones={[4, 5]}
                    empty={
                        status === 'active'
                            ? 'No active agreements. Start one from a plan when a client signs.'
                            : 'No agreements here.'
                    }
                >
                    {agreements.map((agreement) => (
                        <tr key={agreement.id}>
                            <Cell>
                                <Link
                                    href={`/agreements/${agreement.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {agreement.client?.name}
                                </Link>
                                {status === 'all' && (
                                    <div className="mt-1">
                                        <StatusBadge status={agreement.status} />
                                    </div>
                                )}
                            </Cell>
                            <Cell>
                                <div className="text-foreground">{agreement.name}</div>
                                <div className="text-xs text-muted-foreground">{priceLabel(agreement)}</div>
                            </Cell>
                            <Cell>{formatMoney(agreement.monthly_amount)}</Cell>
                            <Cell>
                                <HoursMeter usage={agreement.usage} included={agreement.included_hours} />
                            </Cell>
                            <Cell>
                                {agreement.next_bill_on ? (
                                    formatDate(agreement.next_bill_on)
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
