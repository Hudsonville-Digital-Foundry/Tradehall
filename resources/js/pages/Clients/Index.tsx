import { Link } from '@inertiajs/react';
import { Archive, ArchiveRestore, CornerDownRight, Eye, Pencil, Plus } from 'lucide-react';

import type { CustomFieldList } from '@/components/CustomFields';
import { type Column, DataTable } from '@/components/DataTable';
import { Badge, ButtonLink, PageHeader, buttonVariants } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { ListState } from '@/types';

interface ClientRow {
    id: number;
    name: string;
    parent_id: number | null;
    parent_name: string;
    archived_at: string | null;
    created_at: string;
    contact: { name: string; title: string | null; email: string | null; phone: string | null } | null;
    contact_count: number;
    staff: string[];
    sub_brands: number;
}

export default function ClientsIndex({
    clients,
    list,
    custom_fields,
    can_create,
    can_manage,
}: {
    clients: ClientRow[];
    list: ListState;
    custom_fields: CustomFieldList;
    can_create: boolean;
    can_manage: boolean;
}) {
    const exportHref = `/clients/export${typeof window === 'undefined' ? '' : window.location.search}`;

    const columns: Column<ClientRow>[] = [
        {
            key: 'name',
            header: 'Client',
            sort: 'name',
            cell: (client) => (
                <div className="min-w-40">
                    <div className="flex flex-wrap items-center gap-2">
                        <Link
                            href={`/clients/${client.id}`}
                            className="font-medium text-foreground hover:text-primary hover:underline"
                        >
                            {client.name}
                        </Link>
                        {client.archived_at && <Badge variant="secondary">Archived</Badge>}
                    </div>
                    {client.parent_id ? (
                        <Link
                            href={`/clients/${client.parent_id}`}
                            className="mt-0.5 flex items-center gap-1 text-xs text-muted-foreground hover:underline"
                        >
                            <CornerDownRight className="size-3" aria-hidden />
                            Sub-brand of {client.parent_name}
                        </Link>
                    ) : (
                        client.sub_brands > 0 && (
                            <div className="mt-0.5 text-xs text-muted-foreground">
                                {client.sub_brands} {client.sub_brands === 1 ? 'sub-brand' : 'sub-brands'}
                            </div>
                        )
                    )}
                    {client.contact && (
                        <div className="mt-0.5 text-xs text-muted-foreground sm:hidden">{client.contact.name}</div>
                    )}
                </div>
            ),
        },
        {
            key: 'contact',
            header: 'Primary contact',
            hideOnPhones: true,
            cell: (client) =>
                client.contact ? (
                    <div>
                        <div>{client.contact.name}</div>
                        <div className="text-xs text-muted-foreground">
                            {[client.contact.title, client.contact_count > 1 && `+${client.contact_count - 1} more`]
                                .filter(Boolean)
                                .join(', ')}
                        </div>
                    </div>
                ) : (
                    <span className="text-muted-foreground">None yet</span>
                ),
        },
        {
            key: 'reach',
            header: 'Email and phone',
            hideOnPhones: true,
            cell: (client) => (
                <div className="text-sm">
                    {client.contact?.email ? (
                        <a href={`mailto:${client.contact.email}`} className="break-all hover:underline">
                            {client.contact.email}
                        </a>
                    ) : (
                        !client.contact?.phone && <span className="text-muted-foreground">Not set</span>
                    )}
                    {client.contact?.phone && (
                        <div className="text-xs whitespace-nowrap text-muted-foreground">{client.contact.phone}</div>
                    )}
                </div>
            ),
        },
        {
            key: 'staff',
            header: 'Assigned',
            hideOnPhones: true,
            cell: (client) =>
                client.staff.length > 0 ? (
                    <span className="text-sm">{client.staff.join(', ')}</span>
                ) : (
                    <span className="text-muted-foreground">Nobody</span>
                ),
        },
        {
            key: 'created',
            header: 'Added',
            sort: 'created',
            sortFirst: 'desc',
            hideOnPhones: true,
            cell: (client) => (
                <span className="whitespace-nowrap text-muted-foreground">{formatDate(client.created_at)}</span>
            ),
        },
    ];

    return (
        <AppLayout title="Clients">
            <PageHeader
                title="Clients"
                description="The businesses you work for, with their contacts and sub-brands."
                actions={
                    <>
                        <a href={exportHref} className={buttonVariants({ variant: 'outline' })}>
                            Export CSV
                        </a>
                        {can_create && <ButtonLink href="/clients/create">New client</ButtonLink>}
                    </>
                }
            />
            <DataTable
                list={list}
                rows={clients}
                columns={columns}
                rowKey={(client) => client.id}
                customFields={custom_fields}
                empty={
                    <div className="space-y-3">
                        <p>No clients yet.</p>
                        {can_create && <ButtonLink href="/clients/create">Add your first client</ButtonLink>}
                    </div>
                }
                rowActions={(client) => [
                    { label: 'Open', icon: Eye, href: `/clients/${client.id}` },
                    can_manage && { label: 'Edit', icon: Pencil, href: `/clients/${client.id}/edit` },
                    can_manage &&
                        !client.parent_id &&
                        !client.archived_at && {
                            label: 'Add a sub-brand',
                            icon: Plus,
                            href: `/clients/create?parent=${client.id}`,
                        },
                    '-',
                    can_manage &&
                        (client.archived_at
                            ? {
                                  label: 'Restore',
                                  icon: ArchiveRestore,
                                  method: 'delete',
                                  href: `/clients/${client.id}/archive`,
                              }
                            : {
                                  label: 'Archive',
                                  icon: Archive,
                                  method: 'post',
                                  href: `/clients/${client.id}/archive`,
                                  confirm: {
                                      title: `Archive ${client.name}?`,
                                      description:
                                          (client.sub_brands > 0 ? 'Its sub-brands are archived with it. ' : '') +
                                          'It leaves the clients list and the client choices on new work. Its records, history, and portal sign-ins stay, and you can restore it any time from the Archived tab.',
                                  },
                              }),
                ]}
            />
        </AppLayout>
    );
}
