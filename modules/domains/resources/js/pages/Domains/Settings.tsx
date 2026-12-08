import { router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import { Badge, Button, Checkbox, Field, Input, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { formatDateTime } from '@/lib/format';

import { plural, sectionLabels } from './shared';

interface Connection {
    id: number;
    name: string;
    token_hint: string;
    account_id: string | null;
    accounts: { id: string; name: string }[];
    synced_at: string | null;
    last_error: string | null;
}

interface SyncRun {
    status: 'queued' | 'running' | 'succeeded' | 'failed' | 'cancelled';
    warnings: string[];
    found: number;
    added: number;
    finished_at: string | null;
}

interface Props {
    options: {
        reminder_days: number[];
        portal_fields: string[];
        bill_renewals: boolean;
        renewal_price: string;
        renewal_markup: string;
    };
    connections: { connection: Connection; domains: number; latest_sync: SyncRun | null }[];
    permissions: string[];
    sections: string[];
}

function ConnectionCard({ connection, domains, latest_sync }: Props['connections'][number]) {
    const [editing, setEditing] = useState(false);
    const form = useForm({ name: connection.name, token: '', account_id: connection.account_id ?? '' });
    const disconnect = () => {
        if (confirm(`Disconnect ${connection.name}? Its domains stay, with their clients, until you remove them.`)) {
            router.delete(`/settings/domains/connections/${connection.id}`, { preserveScroll: true });
        }
    };

    return (
        <div className="space-y-3 rounded-lg border p-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0">
                    <div className="font-medium text-foreground">{connection.name}</div>
                    <div className="text-xs text-muted-foreground">
                        Token ending {connection.token_hint} · {plural(domains, 'domain')}
                        {connection.synced_at && <> · Synced {formatDateTime(connection.synced_at)}</>}
                    </div>
                    <div className="mt-1.5 flex flex-wrap gap-1">
                        {connection.accounts.map((account) => (
                            <Badge key={account.id} variant="secondary">
                                {account.name}
                            </Badge>
                        ))}
                    </div>
                </div>
                <div className="flex flex-wrap gap-2">
                    <Button
                        size="sm"
                        variant="outline"
                        onClick={() =>
                            router.post(
                                `/settings/domains/connections/${connection.id}/syncs`,
                                {},
                                { preserveScroll: true },
                            )
                        }
                    >
                        Sync now
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => setEditing(!editing)}>
                        {editing ? 'Cancel' : 'Edit'}
                    </Button>
                    <Button size="sm" variant="ghost" onClick={disconnect}>
                        Disconnect
                    </Button>
                </div>
            </div>
            {connection.last_error && (
                <p className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">
                    The last sync failed: {connection.last_error}
                </p>
            )}
            {latest_sync && ['queued', 'running'].includes(latest_sync.status) && (
                <p className="text-sm text-muted-foreground">A sync is {latest_sync.status}.</p>
            )}
            {latest_sync && latest_sync.warnings.length > 0 && (
                <ul className="space-y-1 rounded-md bg-warning/10 px-3 py-2 text-sm text-warning">
                    {latest_sync.warnings.map((warning) => (
                        <li key={warning}>{warning}</li>
                    ))}
                </ul>
            )}
            {editing && (
                <form
                    className="grid gap-3 sm:grid-cols-3 sm:items-start"
                    onSubmit={(event) => {
                        event.preventDefault();
                        form.put(`/settings/domains/connections/${connection.id}`, {
                            preserveScroll: true,
                            onSuccess: () => setEditing(false),
                        });
                    }}
                >
                    <Field label="Name" error={form.errors.name}>
                        <Input value={form.data.name} onChange={(event) => form.setData('name', event.target.value)} />
                    </Field>
                    <Field label="New token" error={form.errors.token} hint="Leave empty to keep the current one.">
                        <Input
                            type="password"
                            autoComplete="off"
                            value={form.data.token}
                            onChange={(event) => form.setData('token', event.target.value)}
                        />
                    </Field>
                    <Field label="Account ID" error={form.errors.account_id} hint="Empty syncs every account.">
                        <Input
                            value={form.data.account_id}
                            onChange={(event) => form.setData('account_id', event.target.value)}
                        />
                    </Field>
                    <div>
                        <Button type="submit" disabled={form.processing}>
                            Save
                        </Button>
                    </div>
                </form>
            )}
        </div>
    );
}

export default function DomainSettings({ options, connections, permissions, sections }: Props) {
    const connect = useForm({ name: '', token: '', account_id: '' });
    const settings = useForm({
        reminder_days: options.reminder_days.join(', '),
        portal_fields: options.portal_fields,
        bill_renewals: options.bill_renewals,
        renewal_price: Number(options.renewal_price) ? options.renewal_price : '',
        renewal_markup: Number(options.renewal_markup) ? options.renewal_markup : '',
    });

    return (
        <SettingsLayout
            title="Domains"
            description="Cloudflare accounts to sync domains from, renewal reminders, and what clients see by default."
        >
            <div className="space-y-6">
                <Panel
                    title="Cloudflare accounts"
                    description="Domains sync every six hours. Each connection is one API token, which can reach several accounts."
                >
                    <div className="space-y-3">
                        {connections.length === 0 && (
                            <p className="text-sm text-muted-foreground">No Cloudflare account is connected yet.</p>
                        )}
                        {connections.map((entry) => (
                            <ConnectionCard key={entry.connection.id} {...entry} />
                        ))}
                    </div>
                </Panel>
                <Panel title="Connect a Cloudflare account">
                    <div className="mb-4 rounded-md bg-muted px-3 py-3 text-sm text-muted-foreground">
                        <p className="mb-1.5">
                            Create a token in Cloudflare under{' '}
                            <a
                                href="https://dash.cloudflare.com/profile/api-tokens"
                                target="_blank"
                                rel="noreferrer"
                                className="text-primary hover:underline"
                            >
                                My Profile › API Tokens
                            </a>{' '}
                            with these read-only permissions, for the accounts and zones you want:
                        </p>
                        <ul className="list-disc space-y-0.5 pl-5">
                            {permissions.map((permission) => (
                                <li key={permission}>{permission}</li>
                            ))}
                        </ul>
                        <p className="mt-1.5">
                            The token is encrypted here and never shown again or shared with clients.
                        </p>
                    </div>
                    <form
                        className="grid gap-3 sm:grid-cols-3 sm:items-start"
                        onSubmit={(event) => {
                            event.preventDefault();
                            connect.post('/settings/domains/connections', {
                                preserveScroll: true,
                                onSuccess: () => connect.reset(),
                            });
                        }}
                    >
                        <Field label="Name" error={connect.errors.name}>
                            <Input
                                placeholder="McNees Media"
                                value={connect.data.name}
                                onChange={(event) => connect.setData('name', event.target.value)}
                            />
                        </Field>
                        <Field label="API token" error={connect.errors.token}>
                            <Input
                                type="password"
                                autoComplete="off"
                                value={connect.data.token}
                                onChange={(event) => connect.setData('token', event.target.value)}
                            />
                        </Field>
                        <Field
                            label="Account ID (optional)"
                            error={connect.errors.account_id}
                            hint="Empty syncs every account the token reaches."
                        >
                            <Input
                                value={connect.data.account_id}
                                onChange={(event) => connect.setData('account_id', event.target.value)}
                            />
                        </Field>
                        <div>
                            <Button type="submit" disabled={connect.processing}>
                                Connect
                            </Button>
                        </div>
                    </form>
                </Panel>
                <Panel title="Reminders, portal and billing">
                    <form
                        className="space-y-4"
                        onSubmit={(event) => {
                            event.preventDefault();
                            settings.transform((data) => ({
                                ...data,
                                reminder_days: data.reminder_days
                                    .split(/[\s,]+/)
                                    .filter(Boolean)
                                    .map(Number),
                            }));
                            settings.put('/settings/domains', { preserveScroll: true });
                        }}
                    >
                        <Field
                            label="Remind me this many days before a domain expires"
                            error={settings.errors.reminder_days}
                            hint="Each fires the domains.domain_expiring event for automations, and agents hear about domains that won't auto-renew."
                        >
                            <Input
                                value={settings.data.reminder_days}
                                onChange={(event) => settings.setData('reminder_days', event.target.value)}
                                placeholder="60, 30, 14, 7, 1"
                            />
                        </Field>
                        <fieldset className="space-y-2">
                            <legend className="mb-1 text-sm font-medium text-foreground">
                                What clients see of a newly found domain
                            </legend>
                            {sections.map((section) => (
                                <label key={section} className="flex items-start gap-3">
                                    <Checkbox
                                        className="mt-0.5"
                                        checked={settings.data.portal_fields.includes(section)}
                                        onChange={(event) =>
                                            settings.setData(
                                                'portal_fields',
                                                event.target.checked
                                                    ? [...settings.data.portal_fields, section]
                                                    : settings.data.portal_fields.filter((s) => s !== section),
                                            )
                                        }
                                    />
                                    <span className="text-sm">
                                        <span className="block text-foreground">{sectionLabels[section].label}</span>
                                        <span className="text-xs text-muted-foreground">
                                            {sectionLabels[section].detail}
                                        </span>
                                    </span>
                                </label>
                            ))}
                        </fieldset>
                        <fieldset className="space-y-3">
                            <legend className="mb-1 text-sm font-medium text-foreground">Renewal billing</legend>
                            <label className="flex items-start gap-3">
                                <Checkbox
                                    className="mt-0.5"
                                    checked={settings.data.bill_renewals}
                                    onChange={(event) => settings.setData('bill_renewals', event.target.checked)}
                                />
                                <span className="text-sm">
                                    <span className="block text-foreground">Bill clients when a domain renews</span>
                                    <span className="text-xs text-muted-foreground">
                                        When a sync sees the expiry date move forward, the renewal goes on the client's
                                        next invoice. Cloudflare's API has no prices, so set them here or on each
                                        domain.
                                    </span>
                                </span>
                            </label>
                            <div className="grid gap-3 sm:grid-cols-2">
                                <Field
                                    label="Default price a year"
                                    error={settings.errors.renewal_price}
                                    hint="For domains with no cost or price of their own."
                                >
                                    <Input
                                        inputMode="decimal"
                                        placeholder="25.00"
                                        value={settings.data.renewal_price}
                                        onChange={(event) => settings.setData('renewal_price', event.target.value)}
                                    />
                                </Field>
                                <Field
                                    label="Markup on cost (%)"
                                    error={settings.errors.renewal_markup}
                                    hint="Added to a domain's registrar cost."
                                >
                                    <Input
                                        inputMode="decimal"
                                        placeholder="50"
                                        value={settings.data.renewal_markup}
                                        onChange={(event) => settings.setData('renewal_markup', event.target.value)}
                                    />
                                </Field>
                            </div>
                        </fieldset>
                        <Button type="submit" disabled={settings.processing}>
                            Save
                        </Button>
                    </form>
                </Panel>
            </div>
        </SettingsLayout>
    );
}
