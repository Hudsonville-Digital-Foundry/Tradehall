import { Link, router, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import Markdown from '@/components/Markdown';
import { Badge, Button, ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatDateTime } from '@/lib/format';

import { type AccountRow, BilledCell, planLabels, regionLabels, seatsLabel, SyncCell } from './shared';

interface OnePasswordUser {
    id: number;
    uuid: string;
    name: string;
    email: string;
    suspended: boolean;
    joined_at: string | null;
}

interface Props {
    account: AccountRow & { notes: string | null; notes_html: string };
    users: OnePasswordUser[];
    can_manage: boolean;
}

function Detail({ label, children }: { label: string; children: ReactNode }) {
    return (
        <div>
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="mt-0.5 text-sm break-words text-foreground">{children}</dd>
        </div>
    );
}

function UsersPanel({
    account,
    users,
    can_manage,
}: {
    account: AccountRow;
    users: OnePasswordUser[];
    can_manage: boolean;
}) {
    const errors = usePage().props.errors as Record<string, string | undefined>;
    const error = errors.onepassword ?? account.sync_error;

    return (
        <Panel
            title="People with access"
            description={
                account.synced_at
                    ? `Last read ${formatDateTime(account.synced_at)}. Reads again every morning. People who haven't accepted their invitation don't show.`
                    : 'Read who has access to the account, read-only.'
            }
            actions={
                can_manage &&
                account.can_sync && (
                    <Button
                        variant="outline"
                        onClick={() => router.post(`/1password/${account.id}/syncs`, {}, { preserveScroll: true })}
                    >
                        {account.connected_at ? 'Sync now' : 'Check connection'}
                    </Button>
                )
            }
        >
            {error && <p className="mb-3 text-sm text-destructive">{error}</p>}
            {account.plan === 'teams' && (
                <p className="text-sm text-muted-foreground">
                    1Password Teams doesn't include the Users API, so keep the seats up to date by hand.
                </p>
            )}
            {account.plan !== 'teams' && !account.can_sync && (
                <p className="text-sm text-muted-foreground">
                    Add the account ID and an OAuth application's client ID and secret on{' '}
                    <Link href={`/1password/${account.id}/edit`} className="text-primary hover:underline">
                        the account's settings
                    </Link>{' '}
                    to read who has access.
                </p>
            )}
            {users.length > 0 && (
                <Table headers={['Person', 'Joined', '']} hideOnPhones={[2]} empty="">
                    {users.map((u) => (
                        <tr key={u.id}>
                            <Cell>
                                <div className="font-medium">{u.name}</div>
                                <div className="text-xs text-muted-foreground">{u.email}</div>
                            </Cell>
                            <Cell>{u.joined_at ? formatDate(u.joined_at) : '–'}</Cell>
                            <Cell>{u.suspended && <Badge tone="warn">Suspended</Badge>}</Cell>
                        </tr>
                    ))}
                </Table>
            )}
        </Panel>
    );
}

export default function AccountShow({ account, users, can_manage }: Props) {
    const remove = () => {
        if (confirm(`Remove ${account.name}? Its agreement keeps billing what it does.`)) {
            router.delete(`/1password/${account.id}`);
        }
    };
    const billed = account.billed;

    return (
        <AppLayout title={account.name}>
            <PageHeader
                title={account.name}
                description={
                    <>
                        <Link href={`/clients/${account.client_id}`} className="text-primary hover:underline">
                            {account.client?.name}
                        </Link>{' '}
                        · 1Password {planLabels[account.plan]}
                    </>
                }
                actions={
                    can_manage && (
                        <>
                            <ButtonLink variant="outline" href={`/1password/${account.id}/edit`}>
                                Edit
                            </ButtonLink>
                            <Button variant="ghost" onClick={remove}>
                                Remove
                            </Button>
                        </>
                    )
                }
            />
            <div className="grid gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    <Panel title="Seats and billing">
                        <dl className="grid gap-4 sm:grid-cols-3">
                            <Detail label="Seats">
                                {seatsLabel(account)}
                                {(account.unused ?? 0) > 0 && (
                                    <div className="text-xs text-warning">{account.unused} unused</div>
                                )}
                                {account.active_users !== null && account.active_users > account.seats && (
                                    <div className="text-xs text-destructive">More people than seats paid for</div>
                                )}
                            </Detail>
                            <Detail label="Your cost">
                                {account.monthly_cost ? (
                                    `$${account.monthly_cost} a month`
                                ) : (
                                    <span className="text-muted-foreground">Not entered</span>
                                )}
                                {account.cost && (
                                    <div className="text-xs text-muted-foreground">${account.cost} a seat</div>
                                )}
                            </Detail>
                            <Detail label="Billed on">
                                <BilledCell account={account} />
                                {billed?.billed_monthly && (
                                    <div className="text-xs text-muted-foreground">
                                        ${billed.billed_monthly} a month
                                    </div>
                                )}
                            </Detail>
                        </dl>
                        {account.seats_follow_active && (
                            <p className="mt-4 text-xs text-muted-foreground">
                                Each sync sets the seats to the active users, and the agreement follows.
                            </p>
                        )}
                    </Panel>
                    <UsersPanel account={account} users={users} can_manage={can_manage} />
                </div>
                <div className="space-y-6">
                    <Panel title="Details">
                        <dl className="space-y-3">
                            {account.sign_in_address && (
                                <Detail label="Sign-in address">{account.sign_in_address}</Detail>
                            )}
                            <Detail label="1Password bills you">
                                {account.billing === 'annual' ? 'Yearly' : 'Monthly'}
                                {account.renews_on && `, renews ${formatDate(account.renews_on)}`}
                            </Detail>
                            <Detail label="Sync">
                                <SyncCell account={account} />
                            </Detail>
                            {account.account_uuid && (
                                <Detail label="Account ID">
                                    {account.account_uuid} ({regionLabels[account.region]})
                                </Detail>
                            )}
                            {account.oauth_client_id && (
                                <Detail label="OAuth client ID">
                                    {account.oauth_client_id}
                                    {!account.has_secret && (
                                        <div className="text-xs text-destructive">No client secret saved</div>
                                    )}
                                </Detail>
                            )}
                        </dl>
                        {account.notes && (
                            <div className="mt-4 border-t pt-4">
                                <Markdown html={account.notes_html} />
                            </div>
                        )}
                    </Panel>
                </div>
            </div>
        </AppLayout>
    );
}
