import { PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import { hours, HoursMeter, type Pricing, priceLabel, type Usage } from './shared';

interface PortalAgreement {
    id: number;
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
    lines: { description: string; quantity: string; amount: string }[];
    status: 'active' | 'upcoming';
    usage: Usage;
}

export default function PortalPlan({ agreements }: { agreements: PortalAgreement[] }) {
    return (
        <AppLayout title="Your plan">
            <PageHeader
                title="Your plan"
                description="What your monthly plan covers, and the support time used this month."
            />
            {agreements.length === 0 ? (
                <Panel>
                    <p className="py-6 text-center text-sm text-muted-foreground">
                        You don't have a plan with us right now.
                    </p>
                </Panel>
            ) : (
                <div className="space-y-6">
                    {agreements.map((agreement) => (
                        <Panel key={agreement.id} title={agreement.name}>
                            <div className="grid gap-6 md:grid-cols-2">
                                <ul className="divide-y text-sm">
                                    <li className="flex justify-between gap-3 py-2">
                                        <span>{priceLabel(agreement)}</span>
                                        <span>{formatMoney(agreement.plan_amount)}</span>
                                    </li>
                                    {agreement.lines.map((line, i) => (
                                        <li key={i} className="flex justify-between gap-3 py-2">
                                            <span>
                                                {line.description}
                                                {Number(line.quantity) !== 1 && ` × ${Number(line.quantity)}`}
                                            </span>
                                            <span>{formatMoney(line.amount)}</span>
                                        </li>
                                    ))}
                                    <li className="flex justify-between gap-3 py-2 font-medium">
                                        <span>Each month</span>
                                        <span>{formatMoney(agreement.monthly_amount)}</span>
                                    </li>
                                </ul>
                                <div className="space-y-3 text-sm">
                                    {Number(agreement.included_hours) > 0 && (
                                        <div>
                                            <p className="mb-2 text-foreground">
                                                Support time this month ({hours(agreement.included_hours)} included)
                                            </p>
                                            <HoursMeter usage={agreement.usage} included={agreement.included_hours} />
                                        </div>
                                    )}
                                    <p className="text-muted-foreground">
                                        {agreement.status === 'upcoming'
                                            ? `Starts ${formatDate(agreement.starts_on)}.`
                                            : `Since ${formatDate(agreement.starts_on)}.`}{' '}
                                        {agreement.next_bill_on &&
                                            `Next invoice ${formatDate(agreement.next_bill_on)}.`}
                                        {agreement.ends_on && ` Ends ${formatDate(agreement.ends_on)}.`}
                                    </p>
                                </div>
                            </div>
                        </Panel>
                    ))}
                </div>
            )}
        </AppLayout>
    );
}
