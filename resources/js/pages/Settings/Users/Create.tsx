import { Form } from '@inertiajs/react';
import { useState } from 'react';

import { Button, Field, Panel, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import type { Client, Role } from '@/types';

type Kind = 'staff' | 'contact';

export default function UsersCreate({
    kind: initialKind,
    roles,
    clients,
}: {
    kind: Kind;
    roles: Role[];
    clients: Client[];
}) {
    const [kind, setKind] = useState<Kind>(initialKind);

    return (
        <SettingsLayout title="Invite a user" description="They'll get an email with a link to choose their password.">
            <Panel>
                <Form action="/settings/users" method="post" className="max-w-lg space-y-4">
                    {({ errors, processing }) => (
                        <>
                            <fieldset>
                                <legend className="mb-1 block text-sm font-medium text-foreground">Account type</legend>
                                <div className="grid gap-2 sm:grid-cols-2">
                                    {(
                                        [
                                            ['staff', 'Staff', 'Works for your business.'],
                                            ['contact', 'Client contact', 'Signs in to the client portal.'],
                                        ] as const
                                    ).map(([value, label, hint]) => (
                                        <label
                                            key={value}
                                            className={`flex cursor-pointer gap-2 rounded-md border p-3 text-sm ${kind === value ? 'border-primary ring-1 ring-ring' : 'border-input'}`}
                                        >
                                            <input
                                                type="radio"
                                                name="kind"
                                                value={value}
                                                checked={kind === value}
                                                onChange={() => setKind(value)}
                                                className="mt-0.5"
                                            />
                                            <span>
                                                <span className="block font-medium text-foreground">{label}</span>
                                                <span className="block text-muted-foreground">{hint}</span>
                                            </span>
                                        </label>
                                    ))}
                                </div>
                            </fieldset>
                            <Field label="Name" error={errors.name}>
                                <input name="name" autoComplete="off" className={inputClass} />
                            </Field>
                            <Field label="Email" error={errors.email}>
                                <input name="email" type="email" autoComplete="off" className={inputClass} />
                            </Field>
                            {kind === 'staff' ? (
                                <Field label="Role" error={errors.role_id}>
                                    <select name="role_id" defaultValue="" className={inputClass}>
                                        <option value="" disabled>
                                            Pick a role
                                        </option>
                                        {roles.map((role) => (
                                            <option key={role.id} value={role.id}>
                                                {role.name}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                            ) : (
                                <Field label="Client" error={errors.client_id}>
                                    <select name="client_id" defaultValue="" className={inputClass}>
                                        <option value="" disabled>
                                            Pick a client
                                        </option>
                                        {clients.map((client) => (
                                            <option key={client.id} value={client.id}>
                                                {client.name}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                            )}
                            <Button type="submit" disabled={processing}>
                                Send invitation
                            </Button>
                        </>
                    )}
                </Form>
            </Panel>
        </SettingsLayout>
    );
}
