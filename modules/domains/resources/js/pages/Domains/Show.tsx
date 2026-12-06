import { Link, router, useForm } from '@inertiajs/react';

import { type CustomFieldPanel, CustomFieldsPanel } from '@/components/CustomFields';
import { Badge, Button, Checkbox, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatDateTime } from '@/lib/format';

import {
    Detail,
    type DnsRecord,
    DnsTable,
    ExpiryBadge,
    RenewBadge,
    expires,
    plural,
    sectionLabels,
    sslLabels,
    titleOf,
    yesNo,
} from './shared';

interface Domain {
    id: number;
    name: string;
    client_id: number | null;
    client?: { id: number; name: string };
    registrar: 'cloudflare' | 'other';
    account_name: string | null;
    status: string | null;
    registered_on: string | null;
    expires_on: string | null;
    auto_renew: boolean | null;
    locked: boolean | null;
    privacy_mode: string | null;
    zone_id: string | null;
    zone_status: string | null;
    plan: string | null;
    name_servers: string[];
    original_registrar: string | null;
    ssl_mode: string | null;
    dnssec: string | null;
    dns_records: DnsRecord[];
    portal_visible: boolean;
    portal_fields: string[];
    registrant: string | null;
    notes: string | null;
    synced_at: string | null;
    missing_since: string | null;
}

interface Props {
    domain: Domain;
    days_left: number | null;
    clients: { id: number; name: string }[];
    can_manage: boolean;
    custom_fields: CustomFieldPanel;
    sections: string[];
}

export default function DomainShow({ domain, days_left, clients, can_manage, custom_fields, sections }: Props) {
    const form = useForm({
        client_id: domain.client_id ? String(domain.client_id) : '',
        portal_visible: domain.portal_visible,
        portal_fields: domain.portal_fields,
        registrant: domain.registrant ?? '',
        notes: domain.notes ?? '',
        expires_on: domain.registrar === 'other' ? (domain.expires_on ?? '') : '',
    });
    const toggle = (section: string, on: boolean) =>
        form.setData(
            'portal_fields',
            on ? [...form.data.portal_fields, section] : form.data.portal_fields.filter((s) => s !== section),
        );
    const remove = () => {
        if (confirm(`Remove ${domain.name} from Tradehall? A sync adds it back if it's still in Cloudflare.`)) {
            router.delete(`/domains/${domain.id}`);
        }
    };

    return (
        <AppLayout title={domain.name}>
            <PageHeader
                title={domain.name}
                description={
                    <>
                        {domain.client ? (
                            <Link href={`/clients/${domain.client.id}`} className="text-primary hover:underline">
                                {domain.client.name}
                            </Link>
                        ) : (
                            'Not assigned to a client'
                        )}
                        {domain.synced_at && <> · Synced {formatDateTime(domain.synced_at)}</>}
                    </>
                }
                actions={
                    can_manage && (
                        <Button variant="outline" onClick={remove}>
                            Remove
                        </Button>
                    )
                }
            />
            {domain.missing_since && (
                <div className="mb-4 rounded-lg border border-destructive/30 bg-destructive/10 px-4 py-3 text-sm text-destructive">
                    The last sync on {formatDateTime(domain.missing_since)} didn't find this domain in{' '}
                    {domain.account_name ?? 'its Cloudflare account'}. It may have been transferred away or deleted.
                </div>
            )}
            <div className="grid gap-6 lg:grid-cols-[1fr_22rem]">
                <div className="min-w-0 space-y-6">
                    <Panel
                        title="Registration"
                        description={
                            domain.registrar === 'cloudflare'
                                ? 'From Cloudflare Registrar.'
                                : `Registered outside Cloudflare${domain.original_registrar ? ` (${domain.original_registrar})` : ''}, so the renewal date is entered by hand.`
                        }
                    >
                        <dl className="grid grid-cols-2 gap-4 sm:grid-cols-3">
                            <Detail label="Expires">
                                <span className="mr-1.5">{expires(domain.expires_on)}</span>
                                <ExpiryBadge days_left={days_left} auto_renew={domain.auto_renew} />
                            </Detail>
                            <Detail label="Renewal">
                                <RenewBadge auto_renew={domain.auto_renew} registrar={domain.registrar} />
                            </Detail>
                            <Detail label="Status">{titleOf(domain.status)}</Detail>
                            <Detail label="Registered">
                                {domain.registered_on ? formatDate(domain.registered_on) : 'Not known'}
                            </Detail>
                            <Detail label="Transfer lock">{yesNo(domain.locked, 'Locked', 'Unlocked')}</Detail>
                            <Detail label="WHOIS privacy">
                                {domain.privacy_mode === 'redaction' ? 'Redacted' : titleOf(domain.privacy_mode)}
                            </Detail>
                            <Detail label="Registrant">{domain.registrant ?? 'Not recorded'}</Detail>
                            <Detail label="Cloudflare account">{domain.account_name ?? 'Not known'}</Detail>
                        </dl>
                    </Panel>
                    <Panel
                        title="DNS zone"
                        description={domain.zone_id ? undefined : 'This domain has no Cloudflare zone.'}
                    >
                        {domain.zone_id ? (
                            <dl className="grid grid-cols-2 gap-4 sm:grid-cols-3">
                                <Detail label="Zone">{titleOf(domain.zone_status)}</Detail>
                                <Detail label="Plan">{domain.plan ?? 'Not known'}</Detail>
                                <Detail label="SSL mode">
                                    {domain.ssl_mode ? (sslLabels[domain.ssl_mode] ?? domain.ssl_mode) : 'Not known'}
                                </Detail>
                                <Detail label="DNSSEC">{titleOf(domain.dnssec)}</Detail>
                                <div className="col-span-2">
                                    <Detail label="Nameservers">
                                        {domain.name_servers.length ? (
                                            <ul className="font-mono text-xs">
                                                {domain.name_servers.map((ns) => (
                                                    <li key={ns}>{ns}</li>
                                                ))}
                                            </ul>
                                        ) : (
                                            'Not known'
                                        )}
                                    </Detail>
                                </div>
                            </dl>
                        ) : (
                            <p className="text-sm text-muted-foreground">
                                Nameservers, SSL, and DNS records appear once it has one.
                            </p>
                        )}
                    </Panel>
                    {domain.zone_id && (
                        <Panel title="DNS records" description={plural(domain.dns_records.length, 'record')}>
                            {domain.dns_records.length ? (
                                <DnsTable records={domain.dns_records} />
                            ) : (
                                <p className="text-sm text-muted-foreground">No records synced.</p>
                            )}
                        </Panel>
                    )}
                </div>
                <div className="space-y-6">
                    {can_manage ? (
                        <Panel title="Client and portal">
                            <form
                                className="space-y-4"
                                onSubmit={(event) => {
                                    event.preventDefault();
                                    form.transform((data) => ({
                                        ...data,
                                        client_id: data.client_id ? Number(data.client_id) : null,
                                    }));
                                    form.put(`/domains/${domain.id}`, { preserveScroll: true });
                                }}
                            >
                                <Field label="Client" error={form.errors.client_id}>
                                    <Select
                                        value={form.data.client_id}
                                        onChange={(event) => {
                                            form.setData((data) => ({
                                                ...data,
                                                client_id: event.target.value,
                                                portal_visible: event.target.value
                                                    ? data.portal_visible || !domain.client_id
                                                    : false,
                                            }));
                                        }}
                                    >
                                        <option value="">Not assigned</option>
                                        {clients.map((client) => (
                                            <option key={client.id} value={client.id}>
                                                {client.name}
                                            </option>
                                        ))}
                                    </Select>
                                </Field>
                                <label className="flex items-start gap-3">
                                    <Checkbox
                                        className="mt-0.5"
                                        disabled={!form.data.client_id}
                                        checked={form.data.portal_visible}
                                        onChange={(event) => form.setData('portal_visible', event.target.checked)}
                                    />
                                    <span className="text-sm">
                                        <span className="block font-medium text-foreground">
                                            Show in the client portal
                                        </span>
                                        <span className="text-muted-foreground">
                                            Their contacts see the sections below.
                                        </span>
                                    </span>
                                </label>
                                <fieldset
                                    className="space-y-2 rounded-md border p-3 disabled:opacity-50"
                                    disabled={!form.data.portal_visible}
                                >
                                    <legend className="px-1 text-xs font-medium text-muted-foreground">
                                        What they see
                                    </legend>
                                    {sections.map((section) => (
                                        <label key={section} className="flex items-start gap-3">
                                            <Checkbox
                                                className="mt-0.5"
                                                checked={form.data.portal_fields.includes(section)}
                                                onChange={(event) => toggle(section, event.target.checked)}
                                            />
                                            <span className="text-sm">
                                                <span className="block text-foreground">
                                                    {sectionLabels[section].label}
                                                </span>
                                                <span className="text-xs text-muted-foreground">
                                                    {sectionLabels[section].detail}
                                                </span>
                                            </span>
                                        </label>
                                    ))}
                                    {form.errors.portal_fields && (
                                        <p className="text-sm text-destructive">{form.errors.portal_fields}</p>
                                    )}
                                </fieldset>
                                <Field
                                    label="Registrant"
                                    error={form.errors.registrant}
                                    hint="Who legally owns it. Cloudflare's API doesn't share contacts."
                                >
                                    <Input
                                        value={form.data.registrant}
                                        onChange={(event) => form.setData('registrant', event.target.value)}
                                    />
                                </Field>
                                {domain.registrar === 'other' && (
                                    <Field
                                        label="Renewal date"
                                        error={form.errors.expires_on}
                                        hint="From the domain's registrar. Reminders use it."
                                    >
                                        <Input
                                            type="date"
                                            value={form.data.expires_on}
                                            onChange={(event) => form.setData('expires_on', event.target.value)}
                                        />
                                    </Field>
                                )}
                                <Field label="Notes for staff" error={form.errors.notes}>
                                    <Textarea
                                        rows={3}
                                        value={form.data.notes}
                                        onChange={(event) => form.setData('notes', event.target.value)}
                                    />
                                </Field>
                                <Button type="submit" disabled={form.processing}>
                                    Save
                                </Button>
                            </form>
                        </Panel>
                    ) : (
                        <Panel title="Client and portal">
                            <dl className="space-y-3">
                                <Detail label="Portal">
                                    {domain.portal_visible ? (
                                        <Badge variant="success">Visible</Badge>
                                    ) : (
                                        <Badge>Hidden</Badge>
                                    )}
                                </Detail>
                                {domain.notes && <Detail label="Notes">{domain.notes}</Detail>}
                            </dl>
                        </Panel>
                    )}
                    <CustomFieldsPanel panel={custom_fields} />
                </div>
            </div>
        </AppLayout>
    );
}
