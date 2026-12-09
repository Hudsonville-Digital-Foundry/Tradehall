import { Badge } from '@/components/ui';
import { formatDate } from '@/lib/format';

export type Term = 'monthly' | 'annual' | 'three_year';
export type BillsAs = 'none' | 'users' | 'line';
export type AdminAccess = 'gdap' | 'admin_account' | 'none';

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
    term: Term;
    renews_on: string | null;
    auto_renew: boolean;
    cost?: string | null;
    microsoft_seats?: number | null;
    agreement_id?: number | null;
    bills_as?: BillsAs;
    line?: string | null;
    billing?: Billing | null;
}

export interface TenantRow {
    id: number;
    client_id: number;
    client?: { id: number; name: string } | null;
    name: string;
    domain: string;
    tenant_id: string | null;
    admin_access: AdminAccess;
    gdap_expires_on: string | null;
    gdap_days_left: number | null;
    portal_visible: boolean;
    subscriptions: SubscriptionRow[];
    seats: number;
    unused: number;
    billing_mismatches: number;
    graph_consented_at: string | null;
    graph_synced_at: string | null;
    graph_error: string | null;
    seats_follow_microsoft: boolean;
}

export const termLabels: Record<Term, string> = { monthly: 'Monthly', annual: 'Annual', three_year: 'Three years' };

export const accessLabels: Record<AdminAccess, string> = {
    gdap: 'GDAP',
    admin_account: 'Admin account',
    none: 'No admin access',
};

/** The GDAP end date, flagged when it's within 30 days or past. */
export function AccessCell({ tenant }: { tenant: TenantRow }) {
    if (tenant.admin_access !== 'gdap' || !tenant.gdap_expires_on) {
        return <span className="text-muted-foreground">{accessLabels[tenant.admin_access]}</span>;
    }
    const left = tenant.gdap_days_left ?? 0;
    if (left < 0) {
        return <Badge tone="bad">GDAP ended {formatDate(tenant.gdap_expires_on)}</Badge>;
    }

    return (
        <span className={left <= 30 ? 'text-warning' : 'text-foreground'}>
            GDAP to {formatDate(tenant.gdap_expires_on)}
        </span>
    );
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
