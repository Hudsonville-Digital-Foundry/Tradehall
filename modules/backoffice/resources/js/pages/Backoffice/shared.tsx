import { Link } from '@inertiajs/react';

import { Badge } from '@/components/ui';
import { formatDate, formatMoney } from '@/lib/format';

export type Cadence = 'monthly' | 'yearly' | 'one_time';
export type Status = 'running' | 'proposed' | 'planned' | 'deferred' | 'cut';
export type Kind = 'overhead' | 'pass_through';

export interface CostRow {
    id: number;
    account_id: number | null;
    account: string | null;
    name: string;
    category: string;
    amount: string;
    cadence: Cadence;
    status: Status;
    kind: Kind;
    client_id: number | null;
    client: string | null;
    starts_on: string | null;
    next_charge_on: string | null;
    monthly_amount: string;
    days_until_charge: number | null;
    notes: string | null;
    path: string;
}

export interface AccountRow {
    id: number;
    name: string;
    url: string | null;
    login_email: string | null;
    two_factor: string | null;
    paid_with: string | null;
    costs: number;
    running: number;
    monthly: string;
    path: string;
}

export interface BankAccountRow {
    id: number;
    institution: string;
    name: string;
    last4: string | null;
    category: string;
    status: 'active' | 'inactive' | 'disconnected';
    balance: string | null;
    balance_as_of: string | null;
    synced_at: string | null;
    sync_error: string | null;
    label: string;
}

export interface ActualMonth {
    month: string;
    budgeted: string;
    spent: string;
    unbudgeted: string;
    waiting: number;
}

export interface StripeSnapshot {
    available: string;
    pending: string;
    payouts: { amount: string; arrives_on: string; status: string }[] | null;
    read_at: string;
}

export interface BankSummary {
    cash: string;
    accounts: BankAccountRow[];
    actuals: ActualMonth[];
    waiting: number;
    stripe: StripeSnapshot | null;
}

export function monthLabel(month: string, long = false): string {
    const date = new Date(`${month}-01T00:00:00`);

    return date.toLocaleDateString('en-US', long ? { month: 'long', year: 'numeric' } : { month: 'short' });
}

export const cadenceLabels: Record<Cadence, string> = { monthly: 'Monthly', yearly: 'Yearly', one_time: 'One time' };
export const cadenceSuffix: Record<Cadence, string> = { monthly: '/mo', yearly: '/yr', one_time: ' once' };
export const statusLabels: Record<Status, string> = {
    running: 'Running',
    proposed: 'Proposed',
    planned: 'Planned',
    deferred: 'Deferred',
    cut: 'Cut',
};
export const kindLabels: Record<Kind, string> = { overhead: 'Overhead', pass_through: 'Pass-through' };

export const categoryLabels: Record<string, string> = {
    hosting: 'Hosting',
    software: 'Software',
    domains: 'Domains',
    email: 'Email',
    phone: 'Phone',
    ai: 'AI',
    hardware: 'Hardware',
    insurance: 'Insurance',
    legal: 'Legal and filings',
    fees: 'Fees',
    marketing: 'Marketing',
    office: 'Office',
    other: 'Other',
};

export function StatusBadge({ status }: { status: Status }) {
    const tone = status === 'running' ? 'good' : status === 'cut' || status === 'deferred' ? 'neutral' : 'warn';

    return <Badge tone={tone}>{statusLabels[status]}</Badge>;
}

/** The amount with how often it's charged, such as $18.00/mo. */
export function priceOf(cost: { amount: string; cadence: Cadence }): string {
    return formatMoney(cost.amount) + cadenceSuffix[cost.cadence];
}

/** The next charge date, flagged when it's within 30 days. */
export function ChargeCell({ cost }: { cost: CostRow }) {
    if (!cost.next_charge_on) {
        return <span className="text-muted-foreground">–</span>;
    }
    const left = cost.days_until_charge ?? 0;
    const counted = cost.status !== 'cut' && cost.status !== 'deferred';

    return (
        <span className={counted && left >= 0 && left <= 30 ? 'text-warning' : 'text-foreground'}>
            {formatDate(cost.next_charge_on)}
        </span>
    );
}

const sections = [
    { href: '/backoffice', label: 'Budget' },
    { href: '/backoffice/costs', label: 'Costs' },
    { href: '/backoffice/accounts', label: 'Accounts' },
    { href: '/backoffice/bank', label: 'Bank' },
];

/** The tabs across the top of every back office page. */
export function BackofficeTabs({ current }: { current: string }) {
    return (
        <nav className="mb-4 flex flex-wrap gap-2" aria-label="Back office">
            {sections.map((section) => (
                <Link
                    key={section.href}
                    href={section.href}
                    aria-current={current === section.href ? 'page' : undefined}
                    className={`rounded-full border px-3 py-1 text-sm ${
                        current === section.href
                            ? 'border-primary bg-primary text-primary-foreground'
                            : 'border-border bg-card text-foreground hover:bg-accent'
                    }`}
                >
                    {section.label}
                </Link>
            ))}
        </nav>
    );
}
