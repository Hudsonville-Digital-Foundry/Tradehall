import { ButtonLink, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { AccountLine, type AccountRow } from './shared';

export default function OnePasswordIndex({ accounts, can_manage }: { accounts: AccountRow[]; can_manage: boolean }) {
    return (
        <AppLayout title="1Password">
            <PageHeader
                title="1Password"
                description="Client 1Password accounts, the seats you pay for, and what the client is billed."
                actions={can_manage && <ButtonLink href="/1password/create">New account</ButtonLink>}
            />
            <Panel>
                <Table
                    headers={['Account', 'Seats', 'Billed on', '1Password sync']}
                    hideOnPhones={[3, 4]}
                    empty="No accounts yet. Add a client's 1Password account and its seats."
                >
                    {accounts.map((account) => (
                        <AccountLine key={account.id} account={account} detail={account.client?.name} />
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
