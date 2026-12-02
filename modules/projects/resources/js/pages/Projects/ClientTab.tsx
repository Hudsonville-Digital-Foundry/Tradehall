import { Link } from '@inertiajs/react';

import { ButtonLink, Cell, Panel, Table } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import { formatDate } from '@/lib/format';
import type { Client } from '@/types';

import { ProjectBadge } from './Badges';
import type { Project } from './types';

export default function ClientProjects({
    client,
    projects,
    can_manage,
}: {
    client: Client;
    projects: Project[];
    can_manage: boolean;
}) {
    return (
        <ClientLayout client={client}>
            <Panel
                title="Projects"
                actions={
                    can_manage && (
                        <ButtonLink href={`/projects/create?client=${client.id}`} variant="secondary">
                            New project
                        </ButtonLink>
                    )
                }
            >
                <Table headers={['Project', 'Due', 'Status']} empty="No projects yet.">
                    {projects.map((project) => (
                        <tr key={project.id}>
                            <Cell>
                                <Link
                                    href={`/projects/${project.id}`}
                                    className="font-medium text-amber-800 hover:underline"
                                >
                                    {project.name}
                                </Link>
                            </Cell>
                            <Cell>{project.due_on ? formatDate(project.due_on) : 'None'}</Cell>
                            <Cell>
                                <ProjectBadge project={project} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </ClientLayout>
    );
}
