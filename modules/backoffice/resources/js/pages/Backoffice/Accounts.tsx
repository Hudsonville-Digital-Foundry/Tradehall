import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';

import { type AccountRow, BackofficeTabs } from './shared';

export default function Accounts({ accounts, can_manage }: { accounts: AccountRow[]; can_manage: boolean }) {
    return (
        <AppLayout title="Business accounts">
            <PageHeader
                title="Accounts"
                description="The vendors your business has accounts with, where to sign in, and how each is secured. Passwords stay in your password manager."
                actions={can_manage && <ButtonLink href="/backoffice/accounts/create">New account</ButtonLink>}
            />
            <BackofficeTabs current="/backoffice/accounts" />
            <Panel>
                <Table
                    headers={['Account', 'Sign-in', 'Two-factor', 'Monthly']}
                    hideOnPhones={[2, 3]}
                    empty="No accounts yet. Add your host, registrar, and phone provider, or import your costs to add them."
                >
                    {accounts.map((account) => (
                        <tr key={account.id}>
                            <Cell>
                                <Link href={account.path} className="font-medium text-primary hover:underline">
                                    {account.name}
                                </Link>
                                <div className="text-xs text-muted-foreground">
                                    {account.costs === 1 ? '1 cost' : `${account.costs} costs`}
                                    {account.paid_with ? ` · ${account.paid_with}` : ''}
                                </div>
                            </Cell>
                            <Cell>{account.login_email ?? <span className="text-muted-foreground">–</span>}</Cell>
                            <Cell>{account.two_factor ?? <span className="text-muted-foreground">–</span>}</Cell>
                            <Cell className="tabular-nums">{formatMoney(account.monthly)}</Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
