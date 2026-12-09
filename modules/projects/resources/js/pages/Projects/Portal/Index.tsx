import { Link } from '@inertiajs/react';

import BrandName, { useBrandName } from '@/components/BrandName';
import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import { ProjectBadge } from '../Badges';
import type { Project } from '../types';

export default function PortalProjects({ projects }: { projects: Project[] }) {
    const brandName = useBrandName(projects);
    return (
        <AppLayout title="Projects">
            <PageHeader title="Projects" />
            <Panel>
                <Table headers={['Project', 'Due', 'Status']} empty="No projects yet.">
                    {projects.map((project) => (
                        <tr key={project.id}>
                            <Cell>
                                <Link
                                    href={`/portal/projects/${project.id}`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {project.name}
                                </Link>
                                <BrandName name={brandName(project.client_id)} />
                            </Cell>
                            <Cell>{project.due_on ? formatDate(project.due_on) : 'None'}</Cell>
                            <Cell>
                                <ProjectBadge project={project} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
