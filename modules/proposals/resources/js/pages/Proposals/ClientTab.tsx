import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import { formatDate, formatMoney } from '@/lib/format';
import type { Client } from '@/types';

import StatusBadge from './StatusBadge';
import type { Proposal } from './types';

interface Props {
    client: Client;
    proposals: Proposal[];
    can_manage: boolean;
    today: string;
}

export default function ClientProposals({ client, proposals, can_manage, today }: Props) {
    return (
        <ClientLayout client={client}>
            <Panel
                title="Proposals"
                actions={
                    can_manage && (
                        <ButtonLink href={`/proposals/create?client=${client.id}`} variant="outline">
                            New proposal
                        </ButtonLink>
                    )
                }
            >
                <Table
                    headers={['Proposal', 'Valid until', 'Status', 'Total']}
                    hideOnPhones={[2]}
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
                            <Cell>{formatDate(proposal.expires_on)}</Cell>
                            <Cell>
                                <StatusBadge proposal={proposal} today={today} />
                            </Cell>
                            <Cell className="text-right">{formatMoney(proposal.total)}</Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </ClientLayout>
    );
}
