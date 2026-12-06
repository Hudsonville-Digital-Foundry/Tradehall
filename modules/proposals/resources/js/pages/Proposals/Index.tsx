import { Link } from '@inertiajs/react';

import { CustomFieldFilters, type CustomFieldList, listColumns } from '@/components/CustomFields';
import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import StatusBadge from './StatusBadge';
import type { Proposal } from './types';

interface Props {
    custom_fields: CustomFieldList;
    proposals: Proposal[];
    can_manage: boolean;
    today: string;
}

export default function ProposalsIndex({ custom_fields, proposals, can_manage, today }: Props) {
    const columns = listColumns(custom_fields);
    return (
        <AppLayout title="Proposals">
            <PageHeader
                title="Proposals"
                description="A scope, pricing, and contract the client accepts and signs in one step."
                actions={can_manage && <ButtonLink href="/proposals/create">New proposal</ButtonLink>}
            />
            <CustomFieldFilters list={custom_fields} />
            <Panel>
                <Table
                    headers={['Proposal', 'Client', 'Valid until', 'Status', 'Total', ...columns.headers]}
                    hideOnPhones={[3]}
                    empty="No proposals yet."
                >
                    {proposals.map((proposal) => (
                        <tr key={proposal.id}>
                            <Cell>
                                <Link
                                    href={`/proposals/${proposal.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {proposal.title}
                                </Link>
                                <div className="text-xs text-muted-foreground">{proposal.number}</div>
                            </Cell>
                            <Cell>{proposal.client?.name}</Cell>
                            <Cell>{formatDate(proposal.expires_on)}</Cell>
                            <Cell>
                                <StatusBadge proposal={proposal} today={today} />
                            </Cell>
                            <Cell className="text-right">{formatMoney(proposal.total)}</Cell>
                            {columns.cells(proposal.id)}
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
