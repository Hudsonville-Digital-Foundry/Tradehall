import { Badge } from '@/components/ui';
import { formatMoney } from '@/lib/format';

export type Pricing = 'flat' | 'per_user' | 'per_device';
export type Status = 'active' | 'upcoming' | 'ended';

export const pricingOptions: { value: Pricing; label: string }[] = [
    { value: 'per_user', label: 'Per user' },
    { value: 'per_device', label: 'Per device' },
    { value: 'flat', label: 'Flat monthly price' },
];

export interface Plan {
    id: number;
    name: string;
    description: string | null;
    pricing: Pricing;
    price: string;
    included_hours: string;
    active: boolean;
}

export interface Line {
    id?: number;
    description: string;
    quantity: string;
    unit_price: string;
}

export interface Usage {
    hours: string;
    covered: string;
    over: string;
}

export interface AgreementRow {
    id: number;
    client_id: number;
    plan_id: number | null;
    name: string;
    pricing: Pricing;
    price: string;
    quantity: number;
    included_hours: string;
    starts_on: string;
    ends_on: string | null;
    next_bill_on: string | null;
    plan_amount: string;
    monthly_amount: string;
    status: Status;
    usage: Usage;
    client?: { id: number; name: string };
    lines?: Line[];
    notes?: string | null;
}

export interface Bill {
    id: number;
    period_start: string;
    period_end: string;
    amount: string;
    hours_used: string;
    hours_covered: string;
    credit: string;
    invoice_id: number | null;
    invoice_number: string | null;
}

/** "8 users at $65.00", or "$450.00 flat". */
export function priceLabel(a: { pricing: Pricing; price: string; quantity: number }): string {
    if (a.pricing === 'flat') {
        return `${formatMoney(a.price)} a month`;
    }
    const unit = a.pricing === 'per_user' ? 'user' : 'device';

    return `${a.quantity} ${unit}${a.quantity === 1 ? '' : 's'} at ${formatMoney(a.price)}`;
}

export function planPriceLabel(plan: { pricing: Pricing; price: string }): string {
    if (plan.pricing === 'flat') {
        return `${formatMoney(plan.price)} a month`;
    }

    return `${formatMoney(plan.price)} a ${plan.pricing === 'per_user' ? 'user' : 'device'} a month`;
}

export function hours(value: string | number): string {
    const n = Number(value);
    const text = Number.isInteger(n) ? String(n) : n.toFixed(2).replace(/0$/, '');

    return `${text} ${n === 1 ? 'hour' : 'hours'}`;
}

export function StatusBadge({ status }: { status: Status }) {
    if (status === 'ended') {
        return <Badge tone="neutral">Ended</Badge>;
    }
    if (status === 'upcoming') {
        return <Badge tone="warn">Starts soon</Badge>;
    }

    return <Badge tone="good">Active</Badge>;
}

/** A bar of support hours used against what the plan includes. */
export function HoursMeter({ usage, included }: { usage: Usage; included: string }) {
    const used = Number(usage.hours);
    const limit = Number(included);
    const over = Number(usage.over) > 0;
    const width = limit > 0 ? Math.min(100, (used / limit) * 100) : used > 0 ? 100 : 0;

    return (
        <div className="min-w-32">
            <div className="h-1.5 overflow-hidden rounded-full bg-muted">
                <div
                    className={`h-full rounded-full ${over ? 'bg-warning' : 'bg-primary'}`}
                    style={{ width: `${width}%` }}
                />
            </div>
            <div className={`mt-1 text-xs ${over ? 'text-warning' : 'text-muted-foreground'}`}>
                {Number(usage.hours)} of {hours(included)}
                {over && `, ${Number(usage.over)} over`}
            </div>
        </div>
    );
}
