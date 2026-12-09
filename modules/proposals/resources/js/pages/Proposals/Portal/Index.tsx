import { Link } from '@inertiajs/react';

import BrandName, { useBrandName } from '@/components/BrandName';
import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import StatusBadge from '../StatusBadge';
import type { Proposal } from '../types';

export default function PortalProposals({ proposals, today }: { proposals: Proposal[]; today: string }) {
    const brandName = useBrandName(proposals);
    return (
        <AppLayout title="Proposals">
            <PageHeader title="Proposals" />
            <Panel>
                <Table
                    headers={['Proposal', 'Valid until', 'Status', 'Total']}
                    hideOnPhones={[2]}
                    empty="No proposals yet."
                >
                    {proposals.map((proposal) => (
                        <tr key={proposal.id}>
                            <Cell>
                                <Link
                                    href={`/portal/proposals/${proposal.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {proposal.title}
                                </Link>
                                <BrandName name={brandName(proposal.client_id)} />
                                <div className="text-xs text-muted-foreground">{proposal.number}</div>
                            </Cell>
                            <Cell>{formatDate(proposal.expires_on)}</Cell>
                            <Cell>
                                <StatusBadge proposal={proposal} today={today} />
                            </Cell>
                            <Cell className="text-right">{formatMoney(proposal.total)}</Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
