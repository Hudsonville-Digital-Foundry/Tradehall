import { Link } from '@inertiajs/react';
import { ExternalLink, Eye, Pencil, Plus } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';
import type { ListState } from '@/types';

import { type AccountRow, BackofficeTabs } from './shared';

interface Props {
    accounts: AccountRow[];
    list: ListState;
    can_manage: boolean;
}

export default function Accounts({ accounts, list, can_manage }: Props) {
    const columns: Column<AccountRow>[] = [
        {
            key: 'name',
            header: 'Account',
            sort: 'name',
            cell: (account) => (
                <div>
                    <Link
                        href={account.path}
                        className="font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {account.name}
                    </Link>
                    <div className="text-xs text-muted-foreground">
                        {account.costs === 1 ? '1 cost' : `${account.costs} costs`}
                        {account.paid_with ? ` · ${account.paid_with}` : ''}
                    </div>
                </div>
            ),
        },
        {
            key: 'login',
            header: 'Sign-in',
            hideOnPhones: true,
            cell: (account) => account.login_email ?? <span className="text-muted-foreground">–</span>,
        },
        {
            key: 'two_factor',
            header: 'Two-factor',
            hideOnPhones: true,
            cell: (account) => account.two_factor ?? <span className="text-muted-foreground">–</span>,
        },
        {
            key: 'monthly',
            header: 'Monthly',
            sort: 'monthly',
            sortFirst: 'desc',
            className: 'tabular-nums',
            cell: (account) => formatMoney(account.monthly),
        },
    ];

    return (
        <AppLayout title="Business accounts">
            <PageHeader
                title="Accounts"
                description="The vendors your business has accounts with, where to sign in, and how each is secured. Passwords stay in your password manager."
                actions={can_manage && <ButtonLink href="/backoffice/accounts/create">New account</ButtonLink>}
            />
            <BackofficeTabs current="/backoffice/accounts" />
            <DataTable
                list={list}
                rows={accounts}
                columns={columns}
                rowKey={(account) => account.id}
                empty="No accounts yet. Add your host, registrar, and phone provider, or import your costs to add them."
                rowActions={(account) => [
                    { label: 'Open', icon: Eye, href: account.path },
                    account.url && { label: 'Sign in', icon: ExternalLink, href: account.url, newTab: true },
                    can_manage && { label: 'Edit', icon: Pencil, href: `${account.path}/edit` },
                    can_manage && {
                        label: 'Add a cost',
                        icon: Plus,
                        href: `/backoffice/costs/create?account=${account.id}`,
                    },
                ]}
            />
        </AppLayout>
    );
}
