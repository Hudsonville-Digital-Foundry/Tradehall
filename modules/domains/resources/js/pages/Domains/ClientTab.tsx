import { Link } from '@inertiajs/react';

import { Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import type { Client } from '@/types';

import { type DomainRow, ExpiryBadge, RenewBadge, expires } from './shared';

export default function ClientDomains({ client, domains }: { client: Client; domains: DomainRow[] }) {
    return (
        <ClientLayout client={client}>
            <Panel title="Domains">
                <Table
                    headers={['Domain', 'Expires', 'Renewal', 'Portal']}
                    hideOnPhones={[4]}
                    empty="No domains assigned. Assign one from its page under Domains."
                >
                    {domains.map((domain) => (
                        <tr key={domain.id}>
                            <Cell>
                                <Link
                                    href={`/domains/${domain.id}`}
                                    className="font-medium break-all text-primary hover:underline"
                                >
                                    {domain.name}
                                </Link>
                            </Cell>
                            <Cell>
                                <div className="whitespace-nowrap">{expires(domain.expires_on)}</div>
                                <ExpiryBadge days_left={domain.days_left} auto_renew={domain.auto_renew} />
                            </Cell>
                            <Cell>
                                <RenewBadge auto_renew={domain.auto_renew} registrar={domain.registrar} />
                            </Cell>
                            <Cell className="text-muted-foreground">
                                {domain.portal_visible ? 'Visible' : 'Hidden'}
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </ClientLayout>
    );
}
