import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import { seatsLabel, type SubscriptionRow, planLabels } from './shared';

interface PortalCustomer {
    id: number;
    name: string;
    domain: string;
    subscriptions: SubscriptionRow[];
}

export default function PortalWorkspace({ customers }: { customers: PortalCustomer[] }) {
    return (
        <AppLayout title="Google Workspace">
            <PageHeader
                title="Google Workspace"
                description="The Google Workspace licenses we manage for you, how many are in use, and when each renews."
            />
            {customers.length === 0 && (
                <Panel>
                    <p className="py-6 text-center text-sm text-muted-foreground">Nothing to show yet.</p>
                </Panel>
            )}
            <div className="space-y-6">
                {customers.map((customer) => (
                    <Panel key={customer.id} title={customer.name} description={customer.domain}>
                        <Table headers={['License', 'Seats', 'Renews']} hideOnPhones={[3]} empty="No licenses yet.">
                            {customer.subscriptions.map((subscription) => (
                                <tr key={subscription.id}>
                                    <Cell>
                                        <div className="font-medium">{subscription.product}</div>
                                        <div className="text-xs text-muted-foreground">
                                            {planLabels[subscription.plan]}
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
