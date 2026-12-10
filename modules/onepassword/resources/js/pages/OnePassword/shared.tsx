import { Link } from '@inertiajs/react';

import { Badge, Cell } from '@/components/ui';
import { formatDateTime } from '@/lib/format';

export type Plan = 'teams' | 'business' | 'enterprise';
export type BillsAs = 'none' | 'users' | 'line';
export type Region = 'com' | 'ca' | 'eu' | 'ent';
export type Cycle = 'monthly' | 'annual';

export interface Billed {
    agreement_id: number;
    agreement?: string;
    billed?: number;
    matches?: boolean;
    billed_monthly?: string;
    problem?: string;
}

export interface AccountRow {
    id: number;
    client_id: number;
    client?: { id: number; name: string } | null;
    name: string;
    sign_in_address: string | null;
    region: Region;
    plan: Plan;
    account_uuid: string | null;
    oauth_client_id: string | null;
    has_secret: boolean;
    can_sync: boolean;
    seats: number;
    active_users: number | null;
    suspended_users: number | null;
    unused?: number;
    billing: Cycle;
    renews_on: string | null;
    cost: string | null;
    monthly_cost: string | null;
    agreement_id: number | null;
    bills_as: BillsAs;
    line: string | null;
    seats_follow_active: boolean;
    billed: Billed | null;
    connected_at: string | null;
    synced_at: string | null;
    sync_error: string | null;
}

export const planLabels: Record<Plan, string> = { teams: 'Teams', business: 'Business', enterprise: 'Enterprise' };

export const regionLabels: Record<Region, string> = {
    com: '1password.com',
    ca: '1password.ca',
    eu: '1password.eu',
    ent: 'ent.1password.com',
};

/** Whether the account syncs from 1Password, and how it went last time. */
export function SyncCell({ account }: { account: AccountRow }) {
    if (account.sync_error) {
        return <Badge tone="bad">Sync failed</Badge>;
    }
    if (account.synced_at) {
        return <span className="text-muted-foreground">Synced {formatDateTime(account.synced_at)}</span>;
    }
    if (account.plan === 'teams') {
        return <span className="text-muted-foreground">Teams can't sync</span>;
    }
    if (!account.can_sync) {
        return <span className="text-muted-foreground">Not connected</span>;
    }

    return <span className="text-muted-foreground">Not synced yet</span>;
}

export function seatsLabel(account: AccountRow): string {
    return account.active_users === null
        ? `${account.seats} seats`
        : `${account.active_users} of ${account.seats} in use`;
}

/** What the agreement bills for the seats, flagged when it doesn't match. */
export function BilledCell({ account }: { account: AccountRow }) {
    const billed = account.billed;
    if (!billed) {
        return <span className="text-muted-foreground">Not billed</span>;
    }
    if (billed.problem) {
        return <span className="text-destructive">{billed.problem}</span>;
    }
    const what = account.bills_as === 'line' ? `${account.line} on ${billed.agreement}` : billed.agreement;

    return (
        <div>
            <div>{what}</div>
            <div className={billed.matches ? 'text-xs text-muted-foreground' : 'text-xs text-destructive'}>
                Bills {billed.billed}
                {!billed.matches && `, seats are ${account.seats}`}
            </div>
        </div>
    );
}

export function AccountLine({ account, detail }: { account: AccountRow; detail?: string | null }) {
    return (
        <tr>
            <Cell>
                <Link href={`/1password/${account.id}`} className="font-medium text-primary hover:underline">
                    {account.name}
                </Link>
                <div className="text-xs text-muted-foreground">
                    {[detail, planLabels[account.plan]].filter(Boolean).join(' · ')}
                </div>
            </Cell>
            <Cell>
                {seatsLabel(account)}
                {(account.unused ?? 0) > 0 && <div className="text-xs text-warning">{account.unused} unused</div>}
            </Cell>
            <Cell>
                <BilledCell account={account} />
            </Cell>
            <Cell>
                <SyncCell account={account} />
            </Cell>
        </tr>
    );
}
