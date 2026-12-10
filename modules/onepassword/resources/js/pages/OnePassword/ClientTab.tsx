import { ButtonLink, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import type { Client } from '@/types';

import { AccountLine, type AccountRow } from './shared';

export default function ClientOnePassword({
    client,
    accounts,
    can_manage,
}: {
    client: Client;
    accounts: AccountRow[];
    can_manage: boolean;
}) {
    return (
        <ClientLayout client={client}>
            <Panel
                title="1Password"
                actions={
                    can_manage && <ButtonLink href={`/1password/create?client=${client.id}`}>New account</ButtonLink>
                }
            >
                <Table
                    headers={['Account', 'Seats', 'Billed on', '1Password sync']}
                    hideOnPhones={[3, 4]}
                    empty="No accounts yet."
                >
                    {accounts.map((account) => (
                        <AccountLine key={account.id} account={account} detail={account.sign_in_address} />
                    ))}
                </Table>
            </Panel>
        </ClientLayout>
    );
}
