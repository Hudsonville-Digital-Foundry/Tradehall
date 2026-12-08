import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import { formatDate, formatMoney } from '@/lib/format';
import type { Client } from '@/types';

import { type AgreementRow, HoursMeter, priceLabel, StatusBadge } from './shared';

export default function ClientAgreements({
    client,
    agreements,
    can_manage,
}: {
    client: Client;
    agreements: AgreementRow[];
    can_manage: boolean;
}) {
    return (
        <ClientLayout client={client}>
            <Panel
                title="Agreements"
                actions={
                    can_manage && <ButtonLink href={`/agreements/create?client=${client.id}`}>New agreement</ButtonLink>
                }
            >
                <Table
                    headers={['Plan', 'Monthly', 'Hours this month', 'Dates']}
                    hideOnPhones={[3, 4]}
                    empty="No agreement yet."
                >
                    {agreements.map((agreement) => (
                        <tr key={agreement.id}>
                            <Cell>
                                <Link
                                    href={`/agreements/${agreement.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {agreement.name}
                                </Link>
                                <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                                    {priceLabel(agreement)} <StatusBadge status={agreement.status} />
                                </div>
                            </Cell>
                            <Cell>{formatMoney(agreement.monthly_amount)}</Cell>
                            <Cell>
                                <HoursMeter usage={agreement.usage} included={agreement.included_hours} />
                            </Cell>
                            <Cell>
                                {formatDate(agreement.starts_on)}
                                {agreement.ends_on && <> to {formatDate(agreement.ends_on)}</>}
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </ClientLayout>
    );
}
