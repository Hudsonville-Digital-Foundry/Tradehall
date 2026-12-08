import { Link } from '@inertiajs/react';

import Markdown from '@/components/Markdown';
import { type CustomFieldPanel, PortalCustomFields } from '@/components/CustomFields';
import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';

import { MilestoneBadge } from '../Badges';
import Discussion, { FileLink, filesOf } from '../Discussion';
import FormRequests from '../FormRequests';
import {
    type Comment,
    type Milestone,
    type Project,
    type ProjectFormRequest,
    type Task,
    columns,
    progress,
} from '../types';

export default function PortalProject({
    project,
    description_html,
    tasks,
    milestones,
    comments,
    form_requests,
    custom_fields,
}: {
    project: Project;
    description_html: string;
    tasks: Task[];
    milestones: Milestone[];
    comments: Comment[];
    form_requests: ProjectFormRequest[];
    custom_fields?: CustomFieldPanel;
}) {
    const done = progress(tasks);
    const shared = filesOf(comments);
    const waiting = form_requests.filter((request) => request.status === 'open');

    return (
        <AppLayout title={project.name}>
            <PageHeader
                title={project.name}
                description={project.due_on ? `Due ${formatDate(project.due_on)}` : undefined}
            />
            <PortalCustomFields panel={custom_fields} className="mb-6" />
            {waiting.length > 0 && (
                <div className="mb-6 rounded-lg border border-warning/30 bg-warning/10 p-4 text-sm text-foreground">
                    <p className="font-medium">We need a few details from you</p>
                    <ul className="mt-1 space-y-1">
                        {waiting.map((request) => (
                            <li key={request.id}>
                                <Link href={`/portal/forms/${request.id}`} className="text-primary underline">
                                    {request.title}
                                </Link>
                                {request.due_on && (
                                    <span className="text-muted-foreground"> by {formatDate(request.due_on)}</span>
                                )}
                            </li>
                        ))}
                    </ul>
                </div>
            )}
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    {(project.portal_tasks || project.description) && (
                        <Panel title={project.portal_tasks ? `Progress: ${done}%` : 'About this project'}>
                            {project.portal_tasks && (
                                <div className="h-2 overflow-hidden rounded-full bg-muted">
                                    <div className="h-full bg-primary" style={{ width: `${done}%` }} />
                                </div>
                            )}
                            {description_html && (
                                <Markdown
                                    html={description_html}
                                    className={
                                        project.portal_tasks ? 'mt-4 text-muted-foreground' : 'text-muted-foreground'
                                    }
                                />
                            )}
                        </Panel>
                    )}
                    <Panel title="Discussion" description="Questions, details, and files for the team">
                        <Discussion
                            comments={comments}
                            action={`/portal/projects/${project.id}/comments`}
                            filesUrl={`/portal/projects/${project.id}/files/`}
                            staff={false}
                        />
                    </Panel>
                    {project.portal_tasks && (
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
                    )}
                    {project.portal_milestones && (
                        <Panel title="Milestones">
                            <Table
                                headers={['Milestone', 'Due', 'Fee', 'Status']}
                                hideOnPhones={[2]}
                                empty="No milestones."
                            >
                                {milestones.map((milestone) => (
                                    <tr key={milestone.id}>
                                        <Cell>{milestone.name}</Cell>
                                        <Cell>{milestone.due_on ? formatDate(milestone.due_on) : 'None'}</Cell>
                                        <Cell>
                                            {Number(milestone.amount) > 0 ? formatMoney(milestone.amount) : 'None'}
                                        </Cell>
                                        <Cell>
                                            <MilestoneBadge milestone={milestone} />
                                        </Cell>
                                    </tr>
                                ))}
                            </Table>
                        </Panel>
                    )}
                </div>
                <div className="space-y-6">
                    <Panel title={`Files (${shared.length})`}>
                        {shared.length === 0 ? (
                            <p className="text-sm text-muted-foreground">Files you or the team share show here.</p>
                        ) : (
                            <ul className="space-y-2">
                                {shared.map((file) => (
                                    <li key={file.id}>
                                        <FileLink
                                            file={file}
                                            href={`/portal/projects/${project.id}/files/${file.id}`}
                                        />
                                    </li>
                                ))}
                            </ul>
                        )}
                    </Panel>
                    {form_requests.length > 0 && (
                        <Panel title="Forms">
                            <FormRequests
                                requests={form_requests}
                                hrefOf={(request) => `/portal/forms/${request.id}`}
                                empty=""
                            />
                        </Panel>
                    )}
                </div>
            </div>
        </AppLayout>
    );
}
