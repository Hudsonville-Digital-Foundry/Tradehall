import ActivityFeed from '@/components/ActivityFeed';
import { Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import type { Activity, Client, UserSummary } from '@/types';

export default function ClientsShow({
    client,
    contacts,
    activities,
}: {
    client: Client;
    contacts: UserSummary[];
    activities: Activity[];
}) {
    return (
        <ClientLayout client={client}>
            <div className="grid gap-6 md:grid-cols-2">
                <Panel title="Details">
                    <dl className="space-y-2 text-sm">
                        <div>
                            <dt className="text-muted-foreground">Email</dt>
                            <dd>{client.email ?? 'None'}</dd>
                        </div>
                        <div>
                            <dt className="text-muted-foreground">Phone</dt>
                            <dd>{client.phone ?? 'None'}</dd>
                        </div>
                        <div>
                            <dt className="text-muted-foreground">Notes</dt>
                            <dd className="whitespace-pre-line">{client.notes ?? 'None'}</dd>
                        </div>
                    </dl>
                </Panel>
                <Panel title="Portal contacts">
                    <Table headers={['Name', 'Email']} empty="No portal contacts yet.">
                        {contacts.map((contact) => (
                            <tr key={contact.id}>
                                <Cell>{contact.name}</Cell>
                                <Cell>{contact.email}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
                <div className="md:col-span-2">
                    <Panel title="Activity">
                        <ActivityFeed activities={activities} />
                    </Panel>
                </div>
            </div>
        </ClientLayout>
    );
}
