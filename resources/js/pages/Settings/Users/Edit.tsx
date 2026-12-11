import { Form, router } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { Badge, Button, Field, Panel, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import type { Client, Role } from '@/types';

interface Account {
    id: number;
    name: string;
    email: string;
    role_id: number | null;
    client_id: number | null;
    kind: 'staff' | 'contact';
    active: boolean;
    is_you: boolean;
    two_factor: boolean;
    sso_linked: boolean;
}

export default function UsersEdit({ account, roles, clients }: { account: Account; roles: Role[]; clients: Client[] }) {
    const base = `/settings/users/${account.id}`;

    return (
        <SettingsLayout
            title={account.name}
            description={account.kind === 'staff' ? 'Staff account' : 'Client portal login'}
            actions={!account.active && <Badge tone="bad">Deactivated</Badge>}
        >
            <div className="space-y-6">
                <Panel title="Details">
                    <Form action={base} method="put" className="max-w-lg space-y-4">
                        {({ errors, processing }) => (
                            <>
                                <Field label="Name" error={errors.name}>
                                    <input name="name" defaultValue={account.name} className={inputClass} />
                                </Field>
                                <Field label="Email" error={errors.email}>
                                    <input
                                        name="email"
                                        type="email"
                                        defaultValue={account.email}
                                        className={inputClass}
                                    />
                                </Field>
                                {account.kind === 'staff' ? (
                                    <Field label="Role" error={errors.role_id}>
                                        <select
                                            name="role_id"
                                            defaultValue={account.role_id ?? ''}
                                            disabled={account.is_you}
                                            className={inputClass}
                                        >
                                            <option value="" disabled>
                                                Pick a role
                                            </option>
                                            {roles.map((role) => (
                                                <option key={role.id} value={role.id}>
                                                    {role.name}
                                                </option>
                                            ))}
                                        </select>
                                        {account.is_you && (
                                            <>
                                                <input type="hidden" name="role_id" value={account.role_id ?? ''} />
                                                <span className="mt-1 block text-xs text-muted-foreground">
                                                    You can't change your own role.
                                                </span>
                                            </>
                                        )}
                                    </Field>
                                ) : (
                                    <Field label="Client" error={errors.client_id}>
                                        <select
                                            name="client_id"
                                            defaultValue={account.client_id ?? ''}
                                            className={inputClass}
                                        >
                                            {clients.map((client) => (
                                                <option key={client.id} value={client.id}>
                                                    {client.name}
                                                </option>
                                            ))}
                                        </select>
                                    </Field>
                                )}
                                <Button type="submit" disabled={processing}>
                                    Save
                                </Button>
                            </>
                        )}
                    </Form>
                </Panel>

                {!account.is_you && (
                    <Panel title="Access">
                        {account.active ? (
                            <div className="space-y-4">
                                <Action
                                    title="Send a password link"
                                    detail="Emails a link to choose a new password. Use it for a new user who lost their invitation, or someone locked out."
                                >
                                    <Button variant="outline" onClick={() => router.post(`${base}/invitation`)}>
                                        Send link
                                    </Button>
                                </Action>
                                {account.two_factor && (
                                    <Action
                                        title="Turn off two-factor"
                                        detail="For someone who lost their phone and recovery codes. If their role requires two-factor, they set it up again after signing in."
                                    >
                                        <Button
                                            variant="outline"
                                            onClick={() => {
                                                if (window.confirm(`Turn off two-factor for ${account.name}?`)) {
                                                    router.delete(`${base}/two-factor`);
                                                }
                                            }}
                                        >
                                            Turn off
                                        </Button>
                                    </Action>
                                )}
                                {account.sso_linked && (
                                    <Action
                                        title="Unlink single sign-on"
                                        detail="For someone whose provider account was recreated or linked by mistake. Their next single sign-on matches them by email again."
                                    >
                                        <Button
                                            variant="outline"
                                            onClick={() => {
                                                if (window.confirm(`Unlink single sign-on for ${account.name}?`)) {
                                                    router.delete(`${base}/sso`);
                                                }
                                            }}
                                        >
                                            Unlink
                                        </Button>
                                    </Action>
                                )}
                                <Action
                                    title="Deactivate"
                                    detail="Signs them out everywhere and stops them signing in. Their history stays."
                                >
                                    <Button
                                        variant="outline"
                                        className="text-destructive"
                                        onClick={() => {
                                            if (window.confirm(`Deactivate ${account.name}?`)) {
                                                router.post(`${base}/deactivation`);
                                            }
                                        }}
                                    >
                                        Deactivate
                                    </Button>
                                </Action>
                            </div>
                        ) : (
                            <Action
                                title="Reactivate"
                                detail="Lets them sign in again, and emails them a link to choose a new password."
                            >
                                <Button onClick={() => router.delete(`${base}/deactivation`)}>Reactivate</Button>
                            </Action>
                        )}
                    </Panel>
                )}
            </div>
        </SettingsLayout>
    );
}

function Action({ title, detail, children }: { title: string; detail: string; children: ReactNode }) {
    return (
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between sm:gap-6">
            <div>
                <div className="text-sm font-medium text-foreground">{title}</div>
                <div className="text-sm text-muted-foreground">{detail}</div>
            </div>
            <div className="shrink-0">{children}</div>
        </div>
    );
}
