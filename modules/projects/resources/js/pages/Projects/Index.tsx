import { Link } from '@inertiajs/react';
import { Building2, CheckCircle2, Eye, RotateCcw } from 'lucide-react';

import type { CustomFieldList } from '@/components/CustomFields';
import { type Column, DataTable } from '@/components/DataTable';
import { ButtonLink, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';
import type { ListState } from '@/types';

import { ProjectBadge } from './Badges';
import type { Project } from './types';

export default function ProjectsIndex({
    projects,
    list,
    can_manage,
    custom_fields,
}: {
    projects: Project[];
    list: ListState;
    can_manage: boolean;
    custom_fields: CustomFieldList;
}) {
    const columns: Column<Project>[] = [
        {
            key: 'name',
            header: 'Project',
            sort: 'name',
            cell: (project) => (
                <Link
                    href={`/projects/${project.id}`}
                    className="font-medium text-foreground hover:text-primary hover:underline"
                >
                    {project.name}
                </Link>
            ),
        },
        {
            key: 'client',
            header: 'Client',
            sort: 'client',
            cell: (project) =>
                project.client && (
                    <Link href={`/clients/${project.client.id}`} className="hover:underline">
                        {project.client.name}
                    </Link>
                ),
        },
        {
            key: 'due',
            header: 'Due',
            sort: 'due',
            hideOnPhones: true,
            cell: (project) =>
                project.due_on ? (
                    <span className="whitespace-nowrap">{formatDate(project.due_on)}</span>
                ) : (
                    <span className="text-muted-foreground">None</span>
                ),
        },
        { key: 'status', header: 'Status', cell: (project) => <ProjectBadge project={project} /> },
    ];

    return (
        <AppLayout title="Projects">
            <PageHeader
                title="Projects"
                actions={can_manage && <ButtonLink href="/projects/create">New project</ButtonLink>}
            />
            <DataTable
                list={list}
                rows={projects}
                columns={columns}
                rowKey={(project) => project.id}
                customFields={custom_fields}
                empty="No projects yet."
                rowActions={(project) => [
                    { label: 'Open', icon: Eye, href: `/projects/${project.id}` },
                    project.client && { label: 'Go to client', icon: Building2, href: `/clients/${project.client.id}` },
                    '-',
                    can_manage &&
                        (project.status === 'completed'
                            ? {
                                  label: 'Reopen',
                                  icon: RotateCcw,
                                  method: 'patch',
                                  href: `/projects/${project.id}`,
                                  data: { status: 'active' },
                              }
                            : {
                                  label: 'Mark complete',
                                  icon: CheckCircle2,
                                  method: 'patch',
                                  href: `/projects/${project.id}`,
                                  data: { status: 'completed' },
                              }),
                ]}
            />
        </AppLayout>
    );
}
