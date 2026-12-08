import { Form, router, usePage } from '@inertiajs/react';

import { Badge, Button, Cell, Field, Panel, Table, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface Connection {
    id: number;
    name: string;
    client_id: string | null;
    last_used_at: string | null;
    created_at: string;
}

export default function Connections({ endpoint, connections }: { endpoint: string; connections: Connection[] }) {
    const token = usePage().flash?.token;

    return (
        <SettingsLayout
            title="AI connections"
            description="Connect Claude or another MCP client to work in Tradehall with your permissions."
        >
            <div className="space-y-6">
                <Panel title="MCP server address">
                    <code className="block rounded bg-muted px-3 py-2 text-sm">{endpoint}</code>
                    <p className="mt-3 text-sm text-muted-foreground">
                        In Claude, add a custom connector with this address and sign in when asked. For clients that
                        take a header instead, such as Claude Code, make a personal token below and send it as{' '}
                        <code>Authorization: Bearer &lt;token&gt;</code>.
                    </p>
                </Panel>

                {typeof token === 'string' && (
                    <Panel title="Your new token">
                        <p className="mb-2 text-sm text-muted-foreground">Copy it now. It won't be shown again.</p>
                        <code className="block rounded bg-warning/10 px-3 py-2 text-sm break-all">{token}</code>
                    </Panel>
                )}

                <Panel title="Connected apps and tokens">
                    <Table
                        headers={['Name', 'Kind', 'Last used', '']}
                        hideOnPhones={[2]}
                        empty="Nothing is connected yet."
                    >
                        {connections.map((connection) => (
                            <tr key={connection.id}>
                                <Cell>{connection.name}</Cell>
                                <Cell>
                                    <Badge>{connection.client_id ? 'App (OAuth)' : 'Personal token'}</Badge>
                                </Cell>
                                <Cell>
                                    {connection.last_used_at
                                        ? new Date(connection.last_used_at).toLocaleString()
                                        : 'Never'}
                                </Cell>
                                <Cell className="text-right">
                                    <Button
                                        variant="outline"
                                        onClick={() => router.delete(`/settings/connections/${connection.id}`)}
                                    >
                                        Disconnect
                                    </Button>
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>

                <Panel title="New personal token">
                    <Form
                        action="/settings/connections"
                        method="post"
                        className="flex items-start gap-3"
                        resetOnSuccess
                    >
                        {({ errors, processing }) => (
                            <>
                                <div className="flex-1">
                                    <Field label="Name" error={errors.name}>
                                        <input
                                            name="name"
                                            placeholder="Claude Code on my laptop"
                                            className={inputClass}
                                        />
                                    </Field>
                                </div>
                                <Button type="submit" disabled={processing} className="field-offset">
                                    Make token
                                </Button>
                            </>
                        )}
                    </Form>
                </Panel>
            </div>
        </SettingsLayout>
    );
}
