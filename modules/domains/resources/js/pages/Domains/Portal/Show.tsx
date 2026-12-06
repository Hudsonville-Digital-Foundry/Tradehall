import { Link } from '@inertiajs/react';

import { type CustomFieldPanel, PortalCustomFields } from '@/components/CustomFields';
import { Badge, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import { Detail, DnsTable, ExpiryBadge, expires, plural, sslLabels, titleOf, yesNo } from '../shared';
import type { PortalDomain } from './types';

export default function PortalDomain({
    domain,
    custom_fields,
}: {
    domain: PortalDomain;
    custom_fields: CustomFieldPanel;
}) {
    const registration = domain.registration;
    const security = domain.security;

    return (
        <AppLayout title={domain.name}>
            <PageHeader
                title={domain.name}
                description={
                    <Link href="/portal/domains" className="text-primary hover:underline">
                        All domains
                    </Link>
                }
            />
            <div className="space-y-6">
                {registration && (
                    <Panel title="Registration">
                        <dl className="grid grid-cols-2 gap-4 sm:grid-cols-3">
                            <Detail label="Renewal date">
                                <span className="mr-1.5">{expires(registration.expires_on)}</span>
                                <ExpiryBadge
                                    days_left={domain.days_left ?? null}
                                    auto_renew={registration.auto_renew}
                                />
                            </Detail>
                            <Detail label="Renews automatically">
                                {registration.managed_here ? (
                                    registration.auto_renew ? (
                                        <Badge variant="success">Yes</Badge>
                                    ) : (
                                        <Badge variant="warning">No, we renew it for you</Badge>
                                    )
                                ) : (
                                    'Handled with your registrar'
                                )}
                            </Detail>
                            {registration.status && <Detail label="Status">{titleOf(registration.status)}</Detail>}
                            {registration.registered_on && (
                                <Detail label="Registered">{formatDate(registration.registered_on)}</Detail>
                            )}
                            {registration.registrant && (
                                <Detail label="Registered to">{registration.registrant}</Detail>
                            )}
                        </dl>
                    </Panel>
                )}
                {security && (
                    <Panel title="Security">
                        <dl className="grid grid-cols-2 gap-4 sm:grid-cols-4">
                            <Detail label="Transfer lock">{yesNo(security.locked, 'On', 'Off')}</Detail>
                            <Detail label="WHOIS privacy">
                                {security.privacy_mode === 'redaction' ? 'On' : titleOf(security.privacy_mode)}
                            </Detail>
                            <Detail label="HTTPS (SSL) mode">
                                {security.ssl_mode ? (sslLabels[security.ssl_mode] ?? security.ssl_mode) : 'Not known'}
                            </Detail>
                            <Detail label="DNSSEC">{titleOf(security.dnssec)}</Detail>
                        </dl>
                    </Panel>
                )}
                {domain.name_servers && (
                    <Panel title="Nameservers">
                        {domain.name_servers.length ? (
                            <ul className="space-y-1 font-mono text-sm">
                                {domain.name_servers.map((ns) => (
                                    <li key={ns}>{ns}</li>
                                ))}
                            </ul>
                        ) : (
                            <p className="text-sm text-muted-foreground">Not known.</p>
                        )}
                    </Panel>
                )}
                {domain.dns_records && (
                    <Panel title="DNS records" description={plural(domain.dns_records.length, 'record')}>
                        <DnsTable records={domain.dns_records} />
                    </Panel>
                )}
                <PortalCustomFields panel={custom_fields} />
            </div>
        </AppLayout>
    );
}
