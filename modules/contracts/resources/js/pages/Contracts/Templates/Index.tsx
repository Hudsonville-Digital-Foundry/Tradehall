import { Link } from '@inertiajs/react';
import { Pencil, Trash2 } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { ListState } from '@/types';

import type { ContractTemplate } from '../types';

const columns: Column<ContractTemplate>[] = [
    {
        key: 'name',
        header: 'Template',
        sort: 'name',
        cell: (template) => (
            <Link
                href={`/contract-templates/${template.id}/edit`}
                className="font-medium text-foreground hover:text-primary hover:underline"
            >
                {template.name}
            </Link>
        ),
    },
    {
        key: 'updated',
        header: 'Updated',
        sort: 'updated',
        sortFirst: 'desc',
        hideOnPhones: true,
        cell: (template) => formatDate(template.updated_at),
    },
];

export default function TemplatesIndex({ templates, list }: { templates: ContractTemplate[]; list: ListState }) {
    return (
        <AppLayout title="Contract templates">
            <PageHeader
                title="Contract templates"
                description="Reusable contract text. {client}, {business}, and {date} are filled in when a contract starts from one."
                actions={<ButtonLink href="/contract-templates/create">New template</ButtonLink>}
            />
            <DataTable
                list={list}
                rows={templates}
                columns={columns}
                rowKey={(template) => template.id}
                empty="No templates yet."
                rowActions={(template) => [
                    { label: 'Edit', icon: Pencil, href: `/contract-templates/${template.id}/edit` },
                    '-',
                    {
                        label: 'Delete',
                        icon: Trash2,
                        method: 'delete',
                        href: `/contract-templates/${template.id}`,
                        destructive: true,
                        confirm: {
                            title: `Delete the template "${template.name}"?`,
                            description: 'Contracts started from it keep their text.',
                        },
                    },
                ]}
            />
        </AppLayout>
    );
}
