import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import type { Client } from '@/types';

import { CertificateCell, hostLabel, StatusBadge, uptimeLabel, type WebsiteRow } from './shared';

export default function ClientWebsites({
    client,
    websites,
    can_manage,
}: {
    client: Client;
    websites: WebsiteRow[];
    can_manage: boolean;
}) {
    return (
        <ClientLayout client={client}>
            <Panel
                title="Websites"
                actions={
                    can_manage && <ButtonLink href={`/websites/create?client=${client.id}`}>New website</ButtonLink>
                }
            >
                <Table
                    headers={['Website', 'Status', 'Uptime, 30 days', 'Certificate']}
                    hideOnPhones={[3, 4]}
                    empty="No websites yet."
                >
                    {websites.map((website) => (
                        <tr key={website.id}>
                            <Cell>
                                <Link
                                    href={`/websites/${website.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {website.name}
                                </Link>
                                <div className="text-xs text-muted-foreground">
                                    {[website.url, hostLabel(website)].filter(Boolean).join(' · ')}
                                </div>
                            </Cell>
                            <Cell>
                                <StatusBadge status={website.status} />
                            </Cell>
                            <Cell>{uptimeLabel(website.uptime_30d)}</Cell>
                            <Cell>
                                <CertificateCell website={website} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </ClientLayout>
    );
}
