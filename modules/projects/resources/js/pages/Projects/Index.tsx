import { Link } from '@inertiajs/react';

import { CustomFieldFilters, type CustomFieldList, listColumns } from '@/components/CustomFields';
import { ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import { ProjectBadge } from './Badges';
import type { Project } from './types';

export default function ProjectsIndex({
    projects,
    can_manage,
    custom_fields,
}: {
    projects: Project[];
    can_manage: boolean;
    custom_fields: CustomFieldList;
}) {
    const columns = listColumns(custom_fields);
    return (
        <AppLayout title="Projects">
            <PageHeader
                title="Projects"
                actions={can_manage && <ButtonLink href="/projects/create">New project</ButtonLink>}
            />
            <CustomFieldFilters list={custom_fields} />
            <Panel>
                <Table
                    headers={['Project', 'Client', 'Due', 'Status', ...columns.headers]}
                    hideOnPhones={[3]}
                    empty="No projects yet."
                >
                    {projects.map((project) => (
                        <tr key={project.id}>
                            <Cell>
                                <Link
                                    href={`/projects/${project.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {project.name}
                                </Link>
                            </Cell>
                            <Cell>{project.client?.name}</Cell>
                            <Cell>{project.due_on ? formatDate(project.due_on) : 'None'}</Cell>
                            <Cell>
                                <ProjectBadge project={project} />
                            </Cell>
                            {columns.cells(project.id)}
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
