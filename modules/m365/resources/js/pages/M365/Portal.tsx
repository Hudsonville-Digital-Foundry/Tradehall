import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import { seatsLabel, type SubscriptionRow, termLabels } from './shared';

interface PortalTenant {
    id: number;
    name: string;
    domain: string;
    subscriptions: SubscriptionRow[];
}

export default function PortalM365({ tenants }: { tenants: PortalTenant[] }) {
    return (
        <AppLayout title="Microsoft 365">
            <PageHeader
                title="Microsoft 365"
                description="The Microsoft 365 licenses we manage for you, how many are in use, and when each renews."
            />
            {tenants.length === 0 && (
                <Panel>
                    <p className="py-6 text-center text-sm text-muted-foreground">Nothing to show yet.</p>
                </Panel>
            )}
            <div className="space-y-6">
                {tenants.map((tenant) => (
                    <Panel key={tenant.id} title={tenant.name} description={tenant.domain}>
                        <Table headers={['License', 'Seats', 'Renews']} hideOnPhones={[3]} empty="No licenses yet.">
                            {tenant.subscriptions.map((subscription) => (
                                <tr key={subscription.id}>
                                    <Cell>
                                        <div className="font-medium">{subscription.product}</div>
                                        <div className="text-xs text-muted-foreground">
                                            {termLabels[subscription.term]}
                                        </div>
                                    </Cell>
                                    <Cell>
                                        {seatsLabel(subscription)}
                                        {(subscription.unused ?? 0) > 0 && (
                                            <div className="text-xs text-muted-foreground">
                                                {subscription.unused} unused
                                            </div>
                                        )}
                                    </Cell>
                                    <Cell>{subscription.renews_on ? formatDate(subscription.renews_on) : '–'}</Cell>
                                </tr>
                            ))}
                        </Table>
                    </Panel>
                ))}
            </div>
        </AppLayout>
    );
}
