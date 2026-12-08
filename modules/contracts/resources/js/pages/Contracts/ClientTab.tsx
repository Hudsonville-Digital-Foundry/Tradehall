import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import { formatDate } from '@/lib/format';
import type { Client } from '@/types';

import StatusBadge from './StatusBadge';
import type { Contract } from './types';

interface Props {
    client: Client;
    contracts: Contract[];
    can_manage: boolean;
}

export default function ClientContracts({ client, contracts, can_manage }: Props) {
    return (
        <ClientLayout client={client}>
            <Panel
                title="Contracts"
                actions={
                    can_manage && (
                        <ButtonLink href={`/contracts/create?client=${client.id}`} variant="outline">
                            New contract
                        </ButtonLink>
                    )
                }
            >
                <Table
                    headers={['Contract', 'Sent', 'Signed', 'Status']}
                    hideOnPhones={[2, 3]}
                    empty="No contracts yet."
                >
                    {contracts.map((contract) => (
                        <tr key={contract.id}>
                            <Cell>
                                <Link
                                    href={`/contracts/${contract.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {contract.title}
                                </Link>
                                <div className="text-xs text-muted-foreground">{contract.number}</div>
                            </Cell>
                            <Cell>{contract.sent_at ? formatDate(contract.sent_at) : '-'}</Cell>
                            <Cell>{contract.signed_at ? formatDate(contract.signed_at) : '-'}</Cell>
                            <Cell>
                                <StatusBadge status={contract.status} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </ClientLayout>
    );
}
