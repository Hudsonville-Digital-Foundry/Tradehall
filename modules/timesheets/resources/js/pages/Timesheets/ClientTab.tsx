import { Form } from '@inertiajs/react';

import { Badge, Button, Cell, Field, Panel, Table, inputClass } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import { formatDate, formatMoney } from '@/lib/format';
import type { Client } from '@/types';

interface TimeEntry {
    id: number;
    worked_on: string;
    hours: string;
    description: string;
    billable_item_id: number | null;
    user: { id: number; name: string };
}

interface Props {
    client: Client;
    entries: TimeEntry[];
    today: string;
    hourly_rate: string;
}

export default function ClientTime({ client, entries, today, hourly_rate }: Props) {
    return (
        <ClientLayout client={client}>
            <div className="space-y-6">
                <Panel title={`Log time (billed at ${formatMoney(hourly_rate)} an hour)`}>
                    <Form
                        action={`/clients/${client.id}/time`}
                        method="post"
                        resetOnSuccess={['hours', 'description']}
                        className="grid grid-cols-1 gap-3 md:grid-cols-[10rem_7rem_1fr_auto] md:items-start"
                    >
                        {({ errors, processing }) => (
                            <>
                                <Field label="Date" error={errors.worked_on}>
                                    <input type="date" name="worked_on" defaultValue={today} className={inputClass} />
                                </Field>
                                <Field label="Hours" error={errors.hours}>
                                    <input name="hours" inputMode="decimal" placeholder="1.50" className={inputClass} />
                                </Field>
                                <Field label="What did you do?" error={errors.description}>
                                    <input name="description" className={inputClass} />
                                </Field>
                                <Button type="submit" disabled={processing} className="md:field-offset">
                                    Log
                                </Button>
                            </>
                        )}
                    </Form>
                </Panel>
                <Panel title="Time entries">
                    <Table
                        headers={['Date', 'Who', 'Hours', 'Description', '']}
                        hideOnPhones={[2]}
                        empty="No time logged yet."
                    >
                        {entries.map((entry) => (
                            <tr key={entry.id}>
                                <Cell>{formatDate(entry.worked_on)}</Cell>
                                <Cell>{entry.user.name}</Cell>
                                <Cell>{Number(entry.hours)}</Cell>
                                <Cell>{entry.description}</Cell>
                                <Cell>{entry.billable_item_id && <Badge>Sent to billing</Badge>}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
            </div>
        </ClientLayout>
    );
}
