import { Link, router } from '@inertiajs/react';

import { CustomFieldFilters, type CustomFieldList, listColumns } from '@/components/CustomFields';
import { Badge, ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import StageBadge from './StageBadge';
import { type Lead, type Stage, isDue, sourceLabel, stages } from './types';

interface Props {
    leads: Lead[];
    stage: string;
    counts: Partial<Record<Stage, number>>;
    custom_fields: CustomFieldList;
    can_manage: boolean;
    today: string;
}

export default function LeadsIndex({ leads, stage, counts, custom_fields, can_manage, today }: Props) {
    const columns = listColumns(custom_fields);
    const open = (['new', 'checkup_booked', 'checkup_done', 'proposal_sent'] as Stage[]).reduce(
        (sum, s) => sum + (counts[s] ?? 0),
        0,
    );
    const tabs = [
        { value: 'open', label: 'Open', count: open },
        ...stages.map((s) => ({ value: s.value as string, label: s.label, count: counts[s.value] ?? 0 })),
        { value: 'all', label: 'All', count: undefined },
    ];

    return (
        <AppLayout title="Leads">
            <PageHeader
                title="Leads"
                description="Businesses that might become clients, from first contact to signed plan."
                actions={can_manage && <ButtonLink href="/leads/create">New lead</ButtonLink>}
            />
            <div className="mb-4 flex flex-wrap gap-2" role="tablist" aria-label="Stage">
                {tabs.map((tab) => (
                    <button
                        key={tab.value}
                        type="button"
                        role="tab"
                        aria-selected={stage === tab.value}
                        onClick={() => router.get('/leads', { stage: tab.value }, { preserveState: true })}
                        className={`rounded-full border px-3 py-1 text-sm ${
                            stage === tab.value
                                ? 'border-primary bg-primary text-primary-foreground'
                                : 'border-border bg-card text-foreground hover:bg-accent'
                        }`}
                    >
                        {tab.label}
                        {tab.count !== undefined && <span className="ml-1.5 opacity-70">{tab.count}</span>}
                    </button>
                ))}
            </div>
            <CustomFieldFilters list={custom_fields} />
            <Panel>
                <Table
                    headers={['Lead', 'Stage', 'Source', 'Follow up', ...columns.headers]}
                    hideOnPhones={[3]}
                    empty={stage === 'open' ? 'No open leads. Add one when a referral comes in.' : 'No leads here.'}
                >
                    {leads.map((lead) => (
                        <tr key={lead.id}>
                            <Cell>
                                <Link href={`/leads/${lead.id}`} className="font-medium text-primary hover:underline">
                                    {lead.company}
                                </Link>
                                {lead.contact_name && (
                                    <div className="text-xs text-muted-foreground">{lead.contact_name}</div>
                                )}
                            </Cell>
                            <Cell>
                                <StageBadge stage={lead.stage} />
                            </Cell>
                            <Cell>
                                {lead.partner ? (
                                    <Link
                                        href={`/referral-partners/${lead.partner.id}`}
                                        className="text-primary hover:underline"
                                    >
                                        {lead.partner.name}
                                    </Link>
                                ) : (
                                    sourceLabel(lead.source)
                                )}
                            </Cell>
                            <Cell>
                                {lead.follow_up_on ? (
                                    isDue(lead, today) ? (
                                        <Badge tone="warn">{formatDate(lead.follow_up_on)}</Badge>
                                    ) : (
                                        formatDate(lead.follow_up_on)
                                    )
                                ) : (
                                    <span className="text-muted-foreground">None</span>
                                )}
                            </Cell>
                            {columns.cells(lead.id)}
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
