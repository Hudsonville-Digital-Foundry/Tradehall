import { Link } from '@inertiajs/react';

import BrandName, { useBrandName } from '@/components/BrandName';
import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import StatusBadge from '../StatusBadge';
import type { Contract } from '../types';

export default function PortalContracts({ contracts }: { contracts: Contract[] }) {
    const brandName = useBrandName(contracts);
    return (
        <AppLayout title="Contracts">
            <PageHeader title="Contracts" />
            <Panel>
                <Table headers={['Contract', 'Sent', 'Status']} hideOnPhones={[2]} empty="No contracts yet.">
                    {contracts.map((contract) => (
                        <tr key={contract.id}>
                            <Cell>
                                <Link
                                    href={`/portal/contracts/${contract.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {contract.title}
                                </Link>
                                <BrandName name={brandName(contract.client_id)} />
                                <div className="text-xs text-muted-foreground">{contract.number}</div>
                            </Cell>
                            <Cell>{contract.sent_at && formatDate(contract.sent_at)}</Cell>
                            <Cell>
                                <StatusBadge status={contract.status} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
