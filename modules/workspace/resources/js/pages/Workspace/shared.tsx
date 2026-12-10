import { Badge } from '@/components/ui';
import { formatDateTime } from '@/lib/format';

export type Plan = 'flexible' | 'annual';
export type BillsAs = 'none' | 'users' | 'line';

export interface Billing {
    agreement_id: number;
    agreement?: string;
    billed?: number;
    matches?: boolean;
    problem?: string;
}

export interface SubscriptionRow {
    id: number;
    product: string;
    sku?: string | null;
    seats: number;
    assigned: number | null;
    unused?: number;
    plan: Plan;
    renews_on: string | null;
    auto_renew: boolean;
    cost?: string | null;
    agreement_id?: number | null;
    bills_as?: BillsAs;
    line?: string | null;
    billing?: Billing | null;
}

export interface CustomerRow {
    id: number;
    client_id: number;
    client?: { id: number; name: string } | null;
    name: string;
    domain: string;
    admin_email: string | null;
    google_id: string | null;
    portal_visible: boolean;
    subscriptions: SubscriptionRow[];
    seats: number;
    unused: number;
    billing_mismatches: number;
    connected_at: string | null;
    synced_at: string | null;
    sync_error: string | null;
    seats_follow_assigned: boolean;
}

export const planLabels: Record<Plan, string> = { flexible: 'Flexible', annual: 'Annual' };

/** Whether the account syncs from Google, and how it went last time. */
export function SyncCell({ customer }: { customer: CustomerRow }) {
    if (customer.sync_error) {
        return <Badge tone="bad">Sync failed</Badge>;
    }
    if (customer.synced_at) {
        return <span className="text-muted-foreground">Synced {formatDateTime(customer.synced_at)}</span>;
    }
    if (!customer.admin_email) {
        return <span className="text-muted-foreground">Not connected</span>;
    }

    return <span className="text-muted-foreground">Not synced yet</span>;
}

export function seatsLabel(subscription: { seats: number; assigned: number | null }): string {
    return subscription.assigned === null
        ? `${subscription.seats} seats`
        : `${subscription.assigned} of ${subscription.seats} in use`;
}

/** What the agreement bills for the subscription, flagged when it doesn't match the seats. */
export function BillingCell({ subscription }: { subscription: SubscriptionRow }) {
    const billing = subscription.billing;
    if (!billing) {
        return <span className="text-muted-foreground">Not billed</span>;
    }
    if (billing.problem) {
        return <span className="text-destructive">{billing.problem}</span>;
    }
    const what = subscription.bills_as === 'line' ? `${subscription.line} on ${billing.agreement}` : billing.agreement;

    return (
        <div>
            <div>{what}</div>
            <div className={billing.matches ? 'text-xs text-muted-foreground' : 'text-xs text-destructive'}>
                Bills {billing.billed}
                {!billing.matches && `, seats are ${subscription.seats}`}
            </div>
        </div>
    );
}
