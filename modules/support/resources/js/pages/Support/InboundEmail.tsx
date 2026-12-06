import { Link } from '@inertiajs/react';

import { Badge, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';

interface InboundEmail {
    id: number;
    from_address: string;
    from_name: string;
    subject: string;
    outcome: 'opened' | 'replied' | 'ignored' | 'rejected';
    detail: string;
    ticket_id: number | null;
    source: string;
    created_at: string;
}

const outcomes = {
    opened: { label: 'New ticket', variant: 'success' },
    replied: { label: 'Reply', variant: 'success' },
    ignored: { label: 'Ignored', variant: 'secondary' },
    rejected: { label: 'Turned away', variant: 'destructive' },
} as const;

export default function InboundEmailIndex({ emails, address }: { emails: InboundEmail[]; address: string }) {
    return (
        <AppLayout title="Email log">
            <PageHeader
                title="Email log"
                description={`The latest email to ${address}. Anything turned away didn't reach a ticket, so follow up with the sender.`}
            />
            <Panel>
                <Table headers={['From', 'Subject', 'Result', 'Received']} hideOnPhones={[2, 4]} empty="No email yet.">
                    {emails.map((email) => (
                        <tr key={email.id}>
                            <Cell>
                                <span className="block text-foreground">{email.from_name || email.from_address}</span>
                                {email.from_name && (
                                    <span className="block text-xs text-muted-foreground">{email.from_address}</span>
                                )}
                            </Cell>
                            <Cell>{email.subject || '(no subject)'}</Cell>
                            <Cell>
                                <Badge variant={outcomes[email.outcome].variant}>{outcomes[email.outcome].label}</Badge>
                                {email.ticket_id && (
                                    <Link
                                        href={`/tickets/${email.ticket_id}`}
                                        className="ml-2 text-sm text-muted-foreground underline"
                                    >
                                        #{email.ticket_id}
                                    </Link>
                                )}
                                {email.detail && (
                                    <span className="mt-1 block text-xs text-muted-foreground">{email.detail}</span>
                                )}
                            </Cell>
                            <Cell className="whitespace-nowrap">{formatDateTime(email.created_at)}</Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
