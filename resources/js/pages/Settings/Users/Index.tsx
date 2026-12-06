import { Link } from '@inertiajs/react';

import { Badge, ButtonLink, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

type Kind = 'staff' | 'contact';

interface Row {
    id: number;
    name: string;
    email: string;
    kind: Kind;
    role: string | null;
    client: string | null;
    active: boolean;
    two_factor: boolean;
    is_you: boolean;
}

const tabs: { kind: Kind; label: string; href: string }[] = [
    { kind: 'staff', label: 'Staff', href: '/settings/users' },
    { kind: 'contact', label: 'Client contacts', href: '/settings/users?kind=contact' },
];

export default function UsersIndex({ users, kind }: { users: Row[]; kind: Kind }) {
    return (
        <SettingsLayout
            title="Users"
            description="Everyone who can sign in. New users get an email to choose their password."
            actions={
                <ButtonLink href={`/settings/users/create${kind === 'contact' ? '?kind=contact' : ''}`}>
                    {kind === 'contact' ? 'Invite contact' : 'Invite staff'}
                </ButtonLink>
            }
        >
            <div className="mb-4 flex gap-1 border-b border-border">
                {tabs.map((tab) => (
                    <Link
                        key={tab.kind}
                        href={tab.href}
                        className={`-mb-px border-b-2 px-3 py-2 text-sm ${tab.kind === kind ? 'border-primary font-medium text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground'}`}
                    >
                        {tab.label}
                    </Link>
                ))}
            </div>
            <Panel>
                {users.length === 0 ? (
                    <p className="py-6 text-center text-sm text-muted-foreground">
                        {kind === 'contact' ? 'No client contacts can sign in yet.' : 'No staff yet.'}
                    </p>
                ) : (
                    <ul className="-my-2 divide-y divide-border">
                        {users.map((user) => (
                            <li key={user.id}>
                                <Link
                                    href={`/settings/users/${user.id}/edit`}
                                    className="-mx-2 flex items-center justify-between gap-3 rounded-md px-2 py-3 hover:bg-accent"
                                >
                                    <span className="min-w-0">
                                        <span className="block truncate text-sm font-medium text-foreground">
                                            {user.name}
                                            {user.is_you && (
                                                <span className="font-normal text-muted-foreground"> (you)</span>
                                            )}
                                        </span>
                                        <span className="block truncate text-sm text-muted-foreground">
                                            {user.email}
                                        </span>
                                    </span>
                                    <span className="flex shrink-0 flex-col items-end gap-1 sm:flex-row sm:items-center sm:gap-2">
                                        <span className="text-sm text-muted-foreground">
                                            {user.kind === 'staff' ? (user.role ?? 'No role') : user.client}
                                        </span>
                                        {!user.active && <Badge tone="bad">Deactivated</Badge>}
                                        {user.active && user.two_factor && <Badge variant="success">2FA</Badge>}
                                    </span>
                                </Link>
                            </li>
                        ))}
                    </ul>
                )}
            </Panel>
        </SettingsLayout>
    );
}
