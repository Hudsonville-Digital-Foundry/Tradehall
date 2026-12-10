import { Link } from '@inertiajs/react';
import { Mail, Pencil, UserCheck, UserX } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { Badge, ButtonLink } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import type { ListState } from '@/types';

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

export default function UsersIndex({ users, list, kind }: { users: Row[]; list: ListState; kind: Kind }) {
    const columns: Column<Row>[] = [
        {
            key: 'name',
            header: 'Name',
            sort: 'name',
            cell: (user) => (
                <div className="min-w-0">
                    <Link
                        href={`/settings/users/${user.id}/edit`}
                        className="block truncate font-medium text-foreground hover:text-primary hover:underline"
                    >
                        {user.name}
                        {user.is_you && <span className="font-normal text-muted-foreground"> (you)</span>}
                    </Link>
                    <span className="block truncate text-xs text-muted-foreground sm:hidden">{user.email}</span>
                </div>
            ),
        },
        {
            key: 'email',
            header: 'Email',
            sort: 'email',
            hideOnPhones: true,
            className: 'text-muted-foreground',
            cell: (user) => user.email,
        },
        {
            key: 'role',
            header: kind === 'contact' ? 'Client' : 'Role',
            cell: (user) =>
                user.kind === 'staff'
                    ? (user.role ?? <span className="text-muted-foreground">No role</span>)
                    : user.client,
        },
        {
            key: 'status',
            header: 'Status',
            hideOnPhones: true,
            cell: (user) =>
                !user.active ? (
                    <Badge tone="bad">Deactivated</Badge>
                ) : (
                    user.two_factor && <Badge variant="success">2FA</Badge>
                ),
        },
    ];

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
            <DataTable
                list={list}
                rows={users}
                columns={columns}
                rowKey={(user) => user.id}
                empty={kind === 'contact' ? 'No client contacts can sign in yet.' : 'No staff yet.'}
                rowActions={(user) => [
                    { label: 'Edit', icon: Pencil, href: `/settings/users/${user.id}/edit` },
                    user.active &&
                        !user.is_you && {
                            label: 'Send a password link',
                            icon: Mail,
                            method: 'post',
                            href: `/settings/users/${user.id}/invitation`,
                            confirm: {
                                title: `Email ${user.name} a link to choose a password?`,
                                description: `It goes to ${user.email}. Their current password keeps working until they choose a new one.`,
                                action: 'Send',
                            },
                        },
                    '-',
                    !user.is_you &&
                        (user.active
                            ? {
                                  label: 'Deactivate',
                                  icon: UserX,
                                  method: 'post',
                                  href: `/settings/users/${user.id}/deactivation`,
                                  destructive: true,
                                  confirm: {
                                      title: `Deactivate ${user.name}?`,
                                      description: 'They are signed out and cannot sign in until you reactivate them.',
                                  },
                              }
                            : {
                                  label: 'Reactivate',
                                  icon: UserCheck,
                                  method: 'delete',
                                  href: `/settings/users/${user.id}/deactivation`,
                              }),
                ]}
            />
        </SettingsLayout>
    );
}
