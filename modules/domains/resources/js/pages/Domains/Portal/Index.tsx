import { Link } from '@inertiajs/react';

import { Badge, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { ExpiryBadge, expires } from '../shared';
import type { PortalDomain } from './types';

export default function PortalDomains({ domains }: { domains: PortalDomain[] }) {
    return (
        <AppLayout title="Domains">
            <PageHeader title="Domains" description="The domains we look after for you." />
            {domains.length === 0 ? (
                <Panel>
                    <p className="py-6 text-center text-sm text-muted-foreground">No domains to show yet.</p>
                </Panel>
            ) : (
                <div className="grid gap-4 sm:grid-cols-2">
                    {domains.map((domain) => (
                        <Link
                            key={domain.id}
                            href={`/portal/domains/${domain.id}`}
                            className="block rounded-lg border bg-card p-4 transition-colors hover:bg-muted/50"
                        >
                            <div className="font-medium break-all text-foreground">{domain.name}</div>
                            {domain.registration ? (
                                <div className="mt-2 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                                    <span>Renews {expires(domain.registration.expires_on)}</span>
                                    <ExpiryBadge
                                        days_left={domain.days_left ?? null}
                                        auto_renew={domain.registration.auto_renew}
                                    />
                                    {domain.registration.auto_renew && <Badge variant="success">Auto-renews</Badge>}
                                </div>
                            ) : (
                                <div className="mt-2 text-sm text-muted-foreground">View details</div>
                            )}
                        </Link>
                    ))}
                </div>
            )}
        </AppLayout>
    );
}
