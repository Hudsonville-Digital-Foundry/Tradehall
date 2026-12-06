import { Form, router } from '@inertiajs/react';

import { Button, Cell, Field, Panel, Table, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { formatDateTime } from '@/lib/format';

interface Secret {
    id: number;
    name: string;
    description: string | null;
    updated_at: string;
}

export default function Secrets({ secrets }: { secrets: Secret[] }) {
    return (
        <SettingsLayout
            title="Automation secrets"
            description="API keys and tokens automations use by name. Values are encrypted and never shown again."
        >
            <div className="space-y-6">
                <Panel title="Stored secrets">
                    <Table
                        headers={['Name', 'Description', 'Changed', '']}
                        hideOnPhones={[2, 3]}
                        empty="No secrets yet."
                    >
                        {secrets.map((secret) => (
                            <tr key={secret.id}>
                                <Cell>
                                    <code>{secret.name}</code>
                                </Cell>
                                <Cell>{secret.description}</Cell>
                                <Cell>{formatDateTime(secret.updated_at)}</Cell>
                                <Cell className="text-right">
                                    <Button
                                        variant="outline"
                                        onClick={() => router.delete(`/settings/automation-secrets/${secret.id}`)}
                                    >
                                        Delete
                                    </Button>
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
                <Panel title="Add or replace a secret">
                    <Form action="/settings/automation-secrets" method="post" resetOnSuccess className="space-y-3">
                        {({ errors, processing }) => (
                            <>
                                <Field label="Name" error={errors.name}>
                                    <input name="name" className={inputClass} placeholder="mailchimp_key" />
                                </Field>
                                <Field label="Value" error={errors.value}>
                                    <input name="value" type="password" autoComplete="off" className={inputClass} />
                                </Field>
                                <Field label="Description" error={errors.description}>
                                    <input name="description" className={inputClass} />
                                </Field>
                                <Button type="submit" disabled={processing}>
                                    Save secret
                                </Button>
                                <p className="text-xs text-muted-foreground">
                                    Scripts use it as <code>secret: "name"</code> in http.fetch, or{' '}
                                    <code>{'{{secret:name}}'}</code> in a header.
                                </p>
                            </>
                        )}
                    </Form>
                </Panel>
            </div>
        </SettingsLayout>
    );
}
