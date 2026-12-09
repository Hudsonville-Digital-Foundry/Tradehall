import { router, useForm } from '@inertiajs/react';
import { useState } from 'react';

import { Badge, Button, Field, Input, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { formatDateTime } from '@/lib/format';

interface Connection {
    id: number;
    name: string;
    token_hint: string;
    account_id: string | null;
    accounts: { id: string; name: string }[];
    checked_at: string | null;
    synced_at: string | null;
    last_error: string | null;
}

interface Permission {
    name: string;
    use: string;
}

interface Props {
    connections: { connection: Connection; missing: string[] }[];
    permissions: Permission[];
}

function ConnectionCard({ connection, missing }: Props['connections'][number]) {
    const [editing, setEditing] = useState(false);
    const form = useForm({ name: connection.name, token: '', account_id: connection.account_id ?? '' });
    const disconnect = () => {
        if (confirm(`Disconnect ${connection.name}? Domains and website figures already read stay.`)) {
            router.delete(`/settings/cloudflare/connections/${connection.id}`, { preserveScroll: true });
        }
    };

    return (
        <div className="space-y-3 rounded-lg border p-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="min-w-0">
                    <div className="font-medium text-foreground">{connection.name}</div>
                    <div className="text-xs text-muted-foreground">
                        Token ending {connection.token_hint}
                        {connection.synced_at && <> · Last read {formatDateTime(connection.synced_at)}</>}
                        {connection.checked_at && <> · Checked {formatDateTime(connection.checked_at)}</>}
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
                    The last read failed: {connection.last_error}
                </p>
            )}
            {missing.length > 0 && (
                <div className="rounded-md bg-warning/10 px-3 py-2 text-sm text-warning">
                    This token can't read:
                    <ul className="mt-1 list-disc pl-5">
                        {missing.map((permission) => (
                            <li key={permission}>{permission}</li>
                        ))}
                    </ul>
                    Edit the token in Cloudflare to add them, then choose Check tokens.
                </div>
            )}
            {editing && (
                <form
                    className="grid gap-3 sm:grid-cols-3 sm:items-start"
                    onSubmit={(event) => {
                        event.preventDefault();
                        form.put(`/settings/cloudflare/connections/${connection.id}`, {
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
                    <Field label="Account ID" error={form.errors.account_id} hint="Empty reaches every account.">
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

export default function CloudflareSettings({ connections, permissions }: Props) {
    const connect = useForm({ name: '', token: '', account_id: '' });

    return (
        <SettingsLayout
            title="Cloudflare"
            description="The read-only Cloudflare API tokens that Domains and Websites read through."
        >
            <div className="space-y-6">
                <Panel
                    title="Tokens"
                    description="Each token can reach several accounts. Add another for a Cloudflare login of a client's own."
                    actions={
                        connections.length > 0 && (
                            <Button
                                size="sm"
                                variant="outline"
                                onClick={() => router.post('/settings/cloudflare/checks', {}, { preserveScroll: true })}
                            >
                                Check tokens
                            </Button>
                        )
                    }
                >
                    <div className="space-y-3">
                        {connections.length === 0 && (
                            <p className="text-sm text-muted-foreground">No Cloudflare token is connected yet.</p>
                        )}
                        {connections.map((entry) => (
                            <ConnectionCard key={entry.connection.id} {...entry} />
                        ))}
                    </div>
                </Panel>
                <Panel title="Connect a token">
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
                                <li key={permission.name}>
                                    <span className="text-foreground">{permission.name}</span>: {permission.use}
                                </li>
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
                            connect.post('/settings/cloudflare/connections', {
                                preserveScroll: true,
                                onSuccess: () => connect.reset(),
                            });
                        }}
                    >
                        <Field
                            label="Name (optional)"
                            error={connect.errors.name}
                            hint="Defaults to the account's name."
                        >
                            <Input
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
                            hint="Empty reaches every account the token can."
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
            </div>
        </SettingsLayout>
    );
}
