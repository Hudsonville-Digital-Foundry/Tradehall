import { Form, router } from '@inertiajs/react';

import { Button, Field, Panel, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import type { Role } from '@/types';

interface PermissionGroup {
    name: string;
    permissions: { key: string; label: string }[];
}

export default function RoleForm({
    role,
    granted,
    groups,
}: {
    role: Role | null;
    granted: string[];
    groups: PermissionGroup[];
}) {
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
                                        <label key={permission.key} className="flex items-start gap-3 text-sm">
                                            <input
                                                type="checkbox"
                                                name="permissions[]"
                                                value={permission.key}
                                                defaultChecked={granted.includes(permission.key)}
                                                className="mt-0.5 size-4 shrink-0"
                                            />
                                            <span>
                                                <span className="block text-foreground">{permission.label}</span>
                                                <code className="text-xs text-muted-foreground">{permission.key}</code>
                                            </span>
                                        </label>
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
