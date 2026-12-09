import { router, useForm } from '@inertiajs/react';
import { ExternalLink } from 'lucide-react';
import { useState } from 'react';
import type { FormEvent } from 'react';

import { Code, Notice } from '@/components/SettingsParts';
import { Badge, Button, ButtonLink, Checkbox, Dialog, Field, Input, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { formatDateTime } from '@/lib/format';
import { navIcon } from '@/lib/icons';

interface IntegrationField {
    key: string;
    label: string;
    kind: 'text' | 'secret' | 'checkbox';
    hint: string;
    placeholder: string;
    optional: boolean;
}

interface Entry {
    id: number;
    action: 'connected' | 'tested' | 'disconnected';
    ok: boolean;
    message: string;
    user_name: string | null;
    created_at: string;
}

interface Integration {
    key: string;
    name: string;
    summary: string;
    icon: string;
    env_var: string;
    guide: string[];
    docs_url: string;
    fields: IntegrationField[];
    test_input: IntegrationField | null;
    manage_href: string;
    manage_label: string;
    status: {
        connected: boolean;
        from_env: boolean;
        account: string;
        values: Record<string, string>;
        saved: Record<string, boolean>;
        facts: { label: string; value: string }[];
    };
    error: string;
    log: Entry[];
}

const actionLabels: Record<Entry['action'], [string, string]> = {
    connected: ['Connected', 'Connect failed'],
    tested: ['Tested', 'Test failed'],
    disconnected: ['Disconnected', 'Disconnect failed'],
};

export default function Integrations({ integrations }: { integrations: Integration[] }) {
    return (
        <SettingsLayout
            title="Integrations"
            description="Connect the services Tradehall works with. Paste a key and Tradehall checks it and sets up the webhooks for you. Keys are encrypted and never shown again."
        >
            <div className="space-y-6">
                {integrations.map((integration) => (
                    <IntegrationCard key={integration.key} integration={integration} />
                ))}
            </div>
        </SettingsLayout>
    );
}

function IntegrationCard({ integration }: { integration: Integration }) {
    const { key, status } = integration;
    const Icon = navIcon(integration.icon);
    const locked = status.from_env;
    const [confirming, setConfirming] = useState(false);

    const initial: Record<string, string> = {};
    for (const field of integration.fields) {
        initial[field.key] = field.kind === 'secret' ? '' : (status.values[field.key] ?? '');
    }
    const form = useForm({ values: initial });
    const test = useForm({ input: '' });
    const errors = { ...(form.errors as Record<string, string>), ...(test.errors as Record<string, string>) };

    function connect(event: FormEvent) {
        event.preventDefault();
        form.put(`/settings/integrations/${key}`, {
            preserveScroll: true,
            onSuccess: () => {
                const cleared = { ...form.data.values };
                for (const field of integration.fields) {
                    if (field.kind === 'secret') cleared[field.key] = '';
                }
                form.setData('values', cleared);
            },
        });
    }

    function runTest(event: FormEvent) {
        event.preventDefault();
        test.post(`/settings/integrations/${key}/test`, { preserveScroll: true });
    }

    function disconnect() {
        router.delete(`/settings/integrations/${key}`, {
            preserveScroll: true,
            onFinish: () => setConfirming(false),
        });
    }

    const setValue = (field: string, value: string) => form.setData('values', { ...form.data.values, [field]: value });

    return (
        <section id={key} className="scroll-mt-20">
            <Panel
                title={integration.name}
                description={integration.summary}
                actions={
                    <div className="flex items-center gap-2">
                        <Icon className="size-4 text-muted-foreground" aria-hidden />
                        {status.connected ? (
                            <Badge variant="success">{locked ? 'Set in environment' : 'Connected'}</Badge>
                        ) : (
                            <Badge variant="secondary">Not connected</Badge>
                        )}
                    </div>
                }
            >
                <div className="space-y-4">
                    {integration.error && <Notice tone="error">{integration.error}</Notice>}
                    {errors[key] && <Notice tone="error">{errors[key]}</Notice>}

                    {status.connected && (status.account || status.facts.length > 0) && (
                        <dl className="grid gap-x-4 gap-y-1 text-sm sm:grid-cols-[10rem_1fr]">
                            {status.account && (
                                <>
                                    <dt className="text-muted-foreground">Account</dt>
                                    <dd className="font-medium [overflow-wrap:anywhere] text-foreground">
                                        {status.account}
                                    </dd>
                                </>
                            )}
                            {status.facts.map((fact) => (
                                <div key={fact.label} className="contents">
                                    <dt className="text-muted-foreground">{fact.label}</dt>
                                    <dd className="[overflow-wrap:anywhere] text-foreground">{fact.value}</dd>
                                </div>
                            ))}
                        </dl>
                    )}

                    {locked && (
                        <Notice>
                            The environment sets <Code>{integration.env_var}</Code>, so this can't be changed here.
                            Remove it from the environment to manage {integration.name} on this page.
                        </Notice>
                    )}

                    {!locked && <Guide integration={integration} open={!status.connected} />}

                    {!locked && integration.manage_href && (
                        <div className="flex justify-end">
                            <ButtonLink href={integration.manage_href}>{integration.manage_label}</ButtonLink>
                        </div>
                    )}

                    {!locked && !integration.manage_href && (
                        <form onSubmit={connect} className="space-y-4">
                            <div className="grid gap-4 sm:grid-cols-2">
                                {integration.fields.map((field) =>
                                    field.kind === 'checkbox' ? (
                                        <label key={field.key} className="flex items-start gap-3 text-sm sm:col-span-2">
                                            <Checkbox
                                                checked={form.data.values[field.key] === 'true'}
                                                onChange={(e) => setValue(field.key, e.target.checked ? 'true' : '')}
                                                className="mt-0.5"
                                            />
                                            <span>
                                                <span className="block font-medium text-foreground">{field.label}</span>
                                                {field.hint && (
                                                    <span className="block text-xs text-muted-foreground">
                                                        {field.hint}
                                                    </span>
                                                )}
                                            </span>
                                        </label>
                                    ) : (
                                        <Field
                                            key={field.key}
                                            label={field.optional ? `${field.label} (optional)` : field.label}
                                            error={errors[`${key}.${field.key}`]}
                                            hint={
                                                field.kind === 'secret' && status.saved[field.key]
                                                    ? 'Saved. Leave empty to keep it.'
                                                    : field.hint
                                            }
                                        >
                                            <Input
                                                type={field.kind === 'secret' ? 'password' : 'text'}
                                                value={form.data.values[field.key]}
                                                onChange={(e) => setValue(field.key, e.target.value)}
                                                placeholder={
                                                    field.kind === 'secret' && status.saved[field.key]
                                                        ? '••••••••'
                                                        : field.placeholder
                                                }
                                                autoComplete={field.kind === 'secret' ? 'new-password' : 'off'}
                                                spellCheck={false}
                                            />
                                        </Field>
                                    ),
                                )}
                            </div>
                            <div className="flex flex-wrap justify-end gap-2">
                                {status.connected && (
                                    <Button
                                        type="button"
                                        variant="outline"
                                        onClick={() => setConfirming(true)}
                                        disabled={form.processing}
                                    >
                                        Disconnect
                                    </Button>
                                )}
                                <Button type="submit" disabled={form.processing}>
                                    {form.processing ? 'Checking…' : status.connected ? 'Save' : 'Connect'}
                                </Button>
                            </div>
                        </form>
                    )}

                    {status.connected && (
                        <form onSubmit={runTest} className="flex flex-wrap items-start gap-3 border-t pt-4">
                            {integration.test_input ? (
                                <div className="min-w-48 flex-1">
                                    <Field
                                        label={`${integration.test_input.label} (optional)`}
                                        error={errors[`${key}.${integration.test_input.key}`]}
                                        hint={integration.test_input.hint}
                                    >
                                        <Input
                                            value={test.data.input}
                                            onChange={(e) => test.setData('input', e.target.value)}
                                            placeholder={integration.test_input.placeholder}
                                        />
                                    </Field>
                                </div>
                            ) : (
                                <p className="min-w-48 flex-1 text-sm text-muted-foreground">
                                    Check the key still works and the webhook still reaches Tradehall.
                                </p>
                            )}
                            <Button
                                type="submit"
                                variant="outline"
                                disabled={test.processing}
                                className={integration.test_input ? 'field-offset' : undefined}
                            >
                                {test.processing ? 'Testing…' : 'Test'}
                            </Button>
                        </form>
                    )}

                    {integration.log.length > 0 && <History entries={integration.log} />}
                </div>
            </Panel>

            <Dialog
                open={confirming}
                onClose={() => setConfirming(false)}
                title={`Disconnect ${integration.name}?`}
                footer={
                    <>
                        <Button variant="outline" onClick={() => setConfirming(false)}>
                            Cancel
                        </Button>
                        <Button variant="destructive" onClick={disconnect}>
                            Disconnect
                        </Button>
                    </>
                }
            >
                <p className="text-sm text-muted-foreground">
                    Tradehall forgets the saved key and removes the webhook it set up. Anything that uses{' '}
                    {integration.name} stops until you connect it again.
                </p>
            </Dialog>
        </section>
    );
}

function Guide({ integration, open }: { integration: Integration; open: boolean }) {
    const steps = (
        <>
            <ol className="list-decimal space-y-1.5 pl-5 text-sm text-muted-foreground">
                {integration.guide.map((step) => (
                    <li key={step}>{step}</li>
                ))}
            </ol>
            {integration.docs_url && (
                <a
                    href={integration.docs_url}
                    target="_blank"
                    rel="noreferrer"
                    className="mt-2 inline-flex items-center gap-1 text-sm text-primary underline-offset-4 hover:underline"
                >
                    Full setup guide <ExternalLink className="size-3.5" aria-hidden />
                </a>
            )}
        </>
    );

    if (open) {
        return <div>{steps}</div>;
    }

    return (
        <details className="text-sm">
            <summary className="cursor-pointer text-muted-foreground hover:text-foreground">Setup steps</summary>
            <div className="mt-2">{steps}</div>
        </details>
    );
}

function History({ entries }: { entries: Entry[] }) {
    return (
        <details className="text-sm">
            <summary className="cursor-pointer text-muted-foreground hover:text-foreground">
                History ({entries.length === 5 ? 'latest 5' : entries.length})
            </summary>
            <ul className="mt-2 divide-y rounded-md border">
                {entries.map((entry) => (
                    <li key={entry.id} className="flex flex-wrap gap-x-3 gap-y-0.5 px-3 py-2">
                        <span className="w-28 shrink-0 text-muted-foreground">{formatDateTime(entry.created_at)}</span>
                        <span className={entry.ok ? 'font-medium text-foreground' : 'font-medium text-destructive'}>
                            {actionLabels[entry.action][entry.ok ? 0 : 1]}
                        </span>
                        {entry.user_name && <span className="text-muted-foreground">by {entry.user_name}</span>}
                        <span className="basis-full text-muted-foreground [overflow-wrap:anywhere]">
                            {entry.message}
                        </span>
                    </li>
                ))}
            </ul>
        </details>
    );
}
