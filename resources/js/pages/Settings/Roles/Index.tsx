import { Link, router } from '@inertiajs/react';

import { Badge, ButtonLink, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface RoleSummary {
    id: number;
    name: string;
    everything: boolean;
    permissions: number;
    users: number;
    requires_two_factor: boolean;
}

export default function RolesIndex({ roles }: { roles: RoleSummary[] }) {
    return (
        <SettingsLayout
            title="Roles and permissions"
            description="A role is a set of permissions. Every staff account and AI agent has one."
            actions={<ButtonLink href="/settings/roles/create">New role</ButtonLink>}
        >
            <Panel>
                <ul className="-my-2 divide-y divide-border">
                    {roles.map((role) => {
                        const summary = (
                            <>
                                <span className="min-w-0">
                                    <span className="block truncate text-sm font-medium text-foreground">
                                        {role.name}
                                    </span>
                                    <span className="block text-sm text-muted-foreground">
                                        {role.users === 1 ? '1 account' : `${role.users} accounts`}
                                    </span>
                                </span>
                                {role.everything ? (
                                    <Badge tone="warn">Every permission</Badge>
                                ) : (
                                    <span className="shrink-0 text-sm text-muted-foreground">
                                        {role.permissions === 1 ? '1 permission' : `${role.permissions} permissions`}
                                    </span>
                                )}
                            </>
                        );

                        return (
                            <li key={role.id}>
                                {role.everything ? (
                                    <div
                                        className="-mx-2 flex items-center justify-between gap-3 px-2 py-3"
                                        title="The owner role always holds every permission, so nobody gets locked out."
                                    >
                                        {summary}
                                    </div>
                                ) : (
                                    <Link
                                        href={`/settings/roles/${role.id}/edit`}
                                        className="-mx-2 flex items-center justify-between gap-3 rounded-md px-2 py-3 hover:bg-accent"
                                    >
                                        {summary}
                                    </Link>
                                )}
                            </li>
                        );
                    })}
                </ul>
            </Panel>
            <p className="mt-3 text-sm text-muted-foreground">
                Roles holding every permission can't be edited, so the business can't lock itself out.
            </p>
            <div className="mt-6">
                <Panel title="Require two-factor">
                    <p className="mb-4 text-sm text-muted-foreground">
                        People with a checked role set up an authenticator app before they can use anything else. AI
                        agents never sign in, so this doesn't affect them.
                    </p>
                    <div className="space-y-3">
                        {roles.map((role) => (
                            <label key={role.id} className="flex items-center gap-3 text-sm text-foreground">
                                <input
                                    type="checkbox"
                                    checked={role.requires_two_factor}
                                    onChange={(event) =>
                                        router.put(
                                            `/settings/roles/${role.id}/two-factor`,
                                            { required: event.target.checked },
                                            { preserveScroll: true },
                                        )
                                    }
                                    className="size-4 shrink-0"
                                />
                                {role.name}
                            </label>
                        ))}
                    </div>
                </Panel>
            </div>
        </SettingsLayout>
    );
}
