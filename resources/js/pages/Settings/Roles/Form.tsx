import { Form, router } from '@inertiajs/react';
import { useState } from 'react';

import { Button, Field, Panel, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import type { Role } from '@/types';

interface PermissionGroup {
    name: string;
    permissions: { key: string; label: string; resource?: string }[];
}

// The scopes a permission on records can be narrowed to, as the Roles page offers them.
const scopeOptions = [
    { value: 'all', label: 'All clients' },
    { value: 'assigned', label: 'Assigned clients' },
];

export default function RoleForm({
    role,
    granted,
    scopes,
    groups,
}: {
    role: Role | null;
    granted: string[];
    scopes: Record<string, string>;
    groups: PermissionGroup[];
}) {
    const [checked, setChecked] = useState<string[]>(granted);

    return (
        <SettingsLayout title={role ? role.name : 'New role'} description="Pick what people with this role may do.">
            <Form
                action={role ? `/settings/roles/${role.id}` : '/settings/roles'}
                method={role ? 'put' : 'post'}
                className="space-y-6"
            >
                {({ errors, processing }) => (
                    <>
                        <Panel>
                            <div className="max-w-lg">
                                <Field label="Name" error={errors.name}>
                                    <input name="name" defaultValue={role?.name ?? ''} className={inputClass} />
                                </Field>
                            </div>
                        </Panel>
                        {errors.permissions && <p className="text-sm text-destructive">{errors.permissions}</p>}
                        {groups.map((group) => (
                            <Panel key={group.name} title={group.name}>
                                <div className="space-y-3">
                                    {group.permissions.map((permission) => (
                                        <div
                                            key={permission.key}
                                            className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2"
                                        >
                                            <label className="flex items-start gap-3 text-sm">
                                                <input
                                                    type="checkbox"
                                                    name="permissions[]"
                                                    value={permission.key}
                                                    checked={checked.includes(permission.key)}
                                                    onChange={(event) =>
                                                        setChecked((current) =>
                                                            event.target.checked
                                                                ? [...current, permission.key]
                                                                : current.filter((key) => key !== permission.key),
                                                        )
                                                    }
                                                    className="mt-0.5 size-4 shrink-0"
                                                />
                                                <span>
                                                    <span className="block text-foreground">{permission.label}</span>
                                                    <code className="text-xs text-muted-foreground">
                                                        {permission.key}
                                                    </code>
                                                </span>
                                            </label>
                                            {permission.resource === 'client' && checked.includes(permission.key) && (
                                                <ScopeSelect
                                                    permission={permission.key}
                                                    current={scopes[permission.key] ?? 'all'}
                                                />
                                            )}
                                        </div>
                                    ))}
                                </div>
                            </Panel>
                        ))}
                        <div className="flex flex-wrap items-center justify-between gap-3">
                            <Button type="submit" disabled={processing}>
                                {role ? 'Save role' : 'Create role'}
                            </Button>
                            {role && (
                                <Button
                                    type="button"
                                    variant="outline"
                                    className="text-destructive"
                                    onClick={() => {
                                        if (window.confirm(`Delete the ${role.name} role?`)) {
                                            router.delete(`/settings/roles/${role.id}`);
                                        }
                                    }}
                                >
                                    Delete role
                                </Button>
                            )}
                        </div>
                    </>
                )}
            </Form>
        </SettingsLayout>
    );
}

function ScopeSelect({ permission, current }: { permission: string; current: string }) {
    return (
        <div className="w-48 shrink-0">
            <select
                name="scopes[]"
                defaultValue={`${permission}=${current}`}
                aria-label={`Which clients for ${permission}`}
                className={inputClass}
            >
                {scopeOptions.map((option) => (
                    <option key={option.value} value={`${permission}=${option.value}`}>
                        {option.label}
                    </option>
                ))}
                {current === 'custom' && <option value={`${permission}=custom`}>Custom conditions</option>}
            </select>
        </div>
    );
}
