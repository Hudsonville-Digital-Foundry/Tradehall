import { Link } from '@inertiajs/react';

import { CustomFieldFilters, type CustomFieldList, listColumns } from '@/components/CustomFields';
import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import StatusBadge from './StatusBadge';
import type { Contract } from './types';

export default function ContractsIndex({
    contracts,
    can_manage,
    custom_fields,
}: {
    contracts: Contract[];
    can_manage: boolean;
    custom_fields: CustomFieldList;
}) {
    const columns = listColumns(custom_fields);
    return (
        <AppLayout title="Contracts">
            <PageHeader
                title="Contracts"
                actions={
                    can_manage && (
                        <>
                            <ButtonLink href="/contract-templates" variant="outline">
                                Templates
                            </ButtonLink>
                            <ButtonLink href="/contracts/create">New contract</ButtonLink>
                        </>
                    )
                }
            />
            <CustomFieldFilters list={custom_fields} />
            <Panel>
                <Table
                    headers={['Contract', 'Client', 'Sent', 'Signed', 'Status', ...columns.headers]}
                    hideOnPhones={[3, 4]}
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
                            <Cell>{contract.client?.name}</Cell>
                            <Cell>{contract.sent_at ? formatDate(contract.sent_at) : '-'}</Cell>
                            <Cell>{contract.signed_at ? formatDate(contract.signed_at) : '-'}</Cell>
                            <Cell>
                                <StatusBadge status={contract.status} />
                            </Cell>
                            {columns.cells(contract.id)}
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
