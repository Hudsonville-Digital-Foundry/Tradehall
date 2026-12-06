import { type CustomFieldPanel, PortalCustomFields } from '@/components/CustomFields';
import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import { MilestoneBadge } from '../Badges';
import { type Milestone, type Project, type Task, columns, progress } from '../types';

export default function PortalProject({
    project,
    tasks,
    milestones,
    custom_fields,
}: {
    project: Project;
    tasks: Task[];
    milestones: Milestone[];
    custom_fields?: CustomFieldPanel;
}) {
    const done = progress(tasks);

    return (
        <AppLayout title={project.name}>
            <PageHeader
                title={project.name}
                description={project.due_on ? `Due ${formatDate(project.due_on)}` : undefined}
            />
            <PortalCustomFields panel={custom_fields} className="mb-6" />
            <div className="space-y-6">
                <Panel title={`Progress: ${done}%`}>
                    <div className="h-2 overflow-hidden rounded-full bg-muted">
                        <div className="h-full bg-primary" style={{ width: `${done}%` }} />
                    </div>
                    {project.description && (
                        <p className="mt-4 text-sm whitespace-pre-line text-muted-foreground">{project.description}</p>
                    )}
                </Panel>
                <Panel title="Tasks">
                    <Table headers={['Task', 'Status']} empty="No tasks yet.">
                        {tasks.map((task) => (
                            <tr key={task.id}>
                                <Cell>{task.title}</Cell>
                                <Cell>{columns.find((column) => column.status === task.status)?.label}</Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
                <Panel title="Milestones">
                    <Table headers={['Milestone', 'Due', 'Fee', 'Status']} hideOnPhones={[2]} empty="No milestones.">
                        {milestones.map((milestone) => (
                            <tr key={milestone.id}>
                                <Cell>{milestone.name}</Cell>
                                <Cell>{milestone.due_on ? formatDate(milestone.due_on) : 'None'}</Cell>
                                <Cell>{Number(milestone.amount) > 0 ? formatMoney(milestone.amount) : 'None'}</Cell>
                                <Cell>
                                    <MilestoneBadge milestone={milestone} />
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
            </div>
        </AppLayout>
    );
}
