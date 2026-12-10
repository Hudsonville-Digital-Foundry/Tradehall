import { Link, router } from '@inertiajs/react';

import Markdown from '@/components/Markdown';
import { Button, ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';

import { type AccountRow, BackofficeTabs, ChargeCell, type CostRow, priceOf, StatusBadge } from './shared';

interface Props {
    account: AccountRow & { notes: string | null; notes_html: string };
    costs: CostRow[];
    can_manage: boolean;
}

function Detail({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div>
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="mt-0.5 text-sm text-foreground">
                {children ?? <span className="text-muted-foreground">–</span>}
            </dd>
        </div>
    );
}

export default function AccountShow({ account, costs, can_manage }: Props) {
    function remove() {
        if (confirm(`Remove ${account.name}? Its costs stay, without an account.`)) {
            router.delete(`/backoffice/accounts/${account.id}`);
        }
    }

    return (
        <AppLayout title={account.name}>
            <PageHeader
                title={account.name}
                description={`${formatMoney(account.monthly)} a month in running costs.`}
                actions={
                    can_manage && (
                        <div className="flex gap-2">
                            <Button variant="outline" onClick={remove}>
                                Remove
                            </Button>
                            <ButtonLink variant="outline" href={`/backoffice/accounts/${account.id}/edit`}>
                                Edit
                            </ButtonLink>
                            <ButtonLink href={`/backoffice/costs/create?account=${account.id}`}>New cost</ButtonLink>
                        </div>
                    )
                }
            />
            <BackofficeTabs current="/backoffice/accounts" />
            <div className="space-y-6">
                <Panel title="Account">
                    <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
                        <Detail label="Sign in at">
                            {account.url && (
                                <a
                                    href={account.url}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="text-primary hover:underline"
                                >
                                    {account.url.replace(/^https?:\/\//, '')}
                                </a>
                            )}
                        </Detail>
                        <Detail label="Login">{account.login_email}</Detail>
                        <Detail label="Two-factor">{account.two_factor}</Detail>
                        <Detail label="Paid with">{account.paid_with}</Detail>
                    </dl>
                    {account.notes && (
                        <div className="mt-4 border-t pt-4">
                            <Markdown html={account.notes_html} />
                        </div>
                    )}
                </Panel>
                <Panel title="Costs">
                    <Table
                        headers={['Cost', 'Amount', 'Status', 'Next charge']}
                        hideOnPhones={[4]}
                        empty="No costs on this account yet."
                    >
                        {costs.map((cost) => (
                            <tr key={cost.id}>
                                <Cell>
                                    {can_manage ? (
                                        <Link href={cost.path} className="font-medium text-primary hover:underline">
                                            {cost.name}
                                        </Link>
                                    ) : (
                                        <span className="font-medium">{cost.name}</span>
                                    )}
                                    {cost.client && (
                                        <div className="text-xs text-muted-foreground">For {cost.client}</div>
                                    )}
                                </Cell>
                                <Cell className="tabular-nums">{priceOf(cost)}</Cell>
                                <Cell>
                                    <StatusBadge status={cost.status} />
                                </Cell>
                                <Cell>
                                    <ChargeCell cost={cost} />
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
            </div>
        </AppLayout>
    );
}
