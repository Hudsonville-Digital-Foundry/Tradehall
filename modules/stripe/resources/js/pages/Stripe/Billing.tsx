import { router } from '@inertiajs/react';

import { Badge, Button, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

interface Card {
    id: string;
    brand: string;
    last4: string;
    exp_month: number;
    exp_year: number;
}

interface Props {
    configured: boolean;
    cards: Card[];
    autopay: boolean;
}

export default function Billing({ configured, cards, autopay }: Props) {
    if (!configured) {
        return (
            <AppLayout title="Billing">
                <PageHeader title="Billing" />
                <Panel>
                    <p className="text-sm text-muted-foreground">Online payments aren't available yet.</p>
                </Panel>
            </AppLayout>
        );
    }

    return (
        <AppLayout title="Billing">
            <PageHeader title="Billing" description="Cards are stored by Stripe. We never see your full card number." />
            <div className="space-y-6">
                <Panel
                    title="Saved cards"
                    actions={
                        <Button variant="outline" onClick={() => router.post('/portal/billing/cards')}>
                            {cards.length > 0 ? 'Manage cards' : 'Add a card'}
                        </Button>
                    }
                >
                    <Table
                        headers={['Card', 'Expires', '']}
                        empty="No saved cards. Save one when you pay an invoice, or add one here."
                    >
                        {cards.map((card, index) => (
                            <tr key={card.id}>
                                <Cell className="capitalize">
                                    {card.brand} ending in {card.last4}
                                </Cell>
                                <Cell>
                                    {String(card.exp_month).padStart(2, '0')}/{card.exp_year}
                                </Cell>
                                <Cell className="text-right">{index === 0 && <Badge>Used for autopay</Badge>}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
                <Panel title="Autopay" actions={autopay ? <Badge tone="good">On</Badge> : <Badge>Off</Badge>}>
                    <p className="max-w-2xl text-sm text-muted-foreground">
                        With autopay on, each new invoice is charged to your most recently saved card on the day it's
                        issued. You still get every invoice by email, and you can turn autopay off at any time.
                    </p>
                    <div className="mt-4">
                        {autopay ? (
                            <Button
                                variant="outline"
                                onClick={() => router.put('/portal/billing/autopay', { enabled: false })}
                            >
                                Turn off autopay
                            </Button>
                        ) : (
                            <Button
                                disabled={cards.length === 0}
                                onClick={() => router.put('/portal/billing/autopay', { enabled: true })}
                            >
                                I agree, turn on autopay
                            </Button>
                        )}
                        {!autopay && cards.length === 0 && (
                            <p className="mt-2 text-xs text-muted-foreground">Save a card first.</p>
                        )}
                    </div>
                </Panel>
            </div>
        </AppLayout>
    );
}
