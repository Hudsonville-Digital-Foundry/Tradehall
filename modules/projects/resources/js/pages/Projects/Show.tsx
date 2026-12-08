import { Form, Link, router, useForm } from '@inertiajs/react';

import Markdown from '@/components/Markdown';
import { type CustomFieldPanel, CustomFieldsPanel } from '@/components/CustomFields';
import { Badge, Button, Cell, Field, PageHeader, Panel, Table, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatMoney } from '@/lib/format';
import type { Client, UserSummary } from '@/types';

import { MilestoneBadge, ProjectBadge } from './Badges';
import Discussion, { FileLink, filesOf } from './Discussion';
import FormRequests from './FormRequests';
import {
    type Comment,
    type Milestone,
    type Project,
    type ProjectFormRequest,
    type Task,
    columns,
    progress,
} from './types';

interface Props {
    comments: Comment[];
    form_requests: ProjectFormRequest[];
    custom_fields: CustomFieldPanel;
    project: Project;
    /** The project's description, rendered from Markdown. */
    description_html: string;
    client: Client;
    tasks: Task[];
    milestones: Milestone[];
    staff: UserSummary[];
    can_manage: boolean;
}

export default function ProjectsShow({
    comments,
    form_requests,
    custom_fields,
    project,
    description_html,
    client,
    tasks,
    milestones,
    staff,
    can_manage,
}: Props) {
    const shared = filesOf(comments);
    const moveTask = (task: Task, status: Task['status']) =>
        router.patch(`/tasks/${task.id}`, { status }, { preserveScroll: true });

    return (
        <AppLayout title={project.name}>
            <PageHeader
                title={project.name}
                description={
                    <>
                        <Link href={`/clients/${client.id}/projects`} className="hover:underline">
                            {client.name}
                        </Link>
                        {project.due_on && <> · due {formatDate(project.due_on)}</>} · {progress(tasks)}% done
                    </>
                }
                actions={
                    <div className="flex items-center gap-3">
                        <ProjectBadge project={project} />
                        {can_manage && (
                            <Button
                                variant="outline"
                                onClick={() =>
                                    router.patch(`/projects/${project.id}`, {
                                        status: project.status === 'active' ? 'completed' : 'active',
                                    })
                                }
                            >
                                {project.status === 'active' ? 'Mark completed' : 'Reopen'}
                            </Button>
                        )}
                    </div>
                }
            />
            <CustomFieldsPanel panel={custom_fields} className="mb-6" />

            {description_html && <Markdown html={description_html} className="mb-6 max-w-3xl text-muted-foreground" />}

            <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
                {columns.map((column) => {
                    const columnTasks = tasks.filter((task) => task.status === column.status);

                    return (
                        <Panel key={column.status} title={`${column.label} (${columnTasks.length})`}>
                            <ul className="space-y-2">
                                {columnTasks.map((task) => (
                                    <li key={task.id} className="rounded-md border border-border p-3 text-sm">
                                        <div className="font-medium">{task.title}</div>
                                        <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                                            {task.assignee && <span>{task.assignee.name}</span>}
                                            {task.due_on && <span>Due {formatDate(task.due_on)}</span>}
                                            {!task.visible_to_client && <Badge>Internal</Badge>}
                                        </div>
                                        {can_manage && (
                                            <div className="mt-2 flex flex-wrap gap-2">
                                                {columns
                                                    .filter((other) => other.status !== task.status)
                                                    .map((other) => (
                                                        <button
                                                            key={other.status}
                                                            type="button"
                                                            className="rounded-md border border-border px-2.5 py-1.5 text-xs font-medium text-primary hover:bg-accent sm:border-0 sm:p-0 sm:hover:bg-transparent sm:hover:underline"
                                                            onClick={() => moveTask(task, other.status)}
                                                        >
                                                            → {other.label}
                                                        </button>
                                                    ))}
                                            </div>
                                        )}
                                    </li>
                                ))}
                                {columnTasks.length === 0 && (
                                    <li className="text-sm text-muted-foreground">Nothing here.</li>
                                )}
                            </ul>
                        </Panel>
                    );
                })}
            </div>

            {can_manage && (
                <div className="mt-6">
                    <Panel title="Add a task">
                        <Form
                            action={`/projects/${project.id}/tasks`}
                            method="post"
                            resetOnSuccess
                            options={{ preserveScroll: true }}
                            className="grid grid-cols-1 gap-3 md:grid-cols-[1fr_12rem_10rem_auto_auto] md:items-start"
                        >
                            {({ errors, processing }) => (
                                <>
                                    <Field label="Task" error={errors.title}>
                                        <input name="title" className={inputClass} />
                                    </Field>
                                    <Field label="Assignee" error={errors.assignee_id}>
                                        <select name="assignee_id" defaultValue="" className={inputClass}>
                                            <option value="">Nobody</option>
                                            {staff.map((user) => (
                                                <option key={user.id} value={user.id}>
                                                    {user.name}
                                                </option>
                                            ))}
                                        </select>
                                    </Field>
                                    <Field label="Due" error={errors.due_on}>
                                        <input type="date" name="due_on" className={inputClass} />
                                    </Field>
                                    <label className="flex items-center gap-2 text-sm text-foreground md:field-offset md:h-9">
                                        <input type="checkbox" name="internal" value="true" /> Staff only
                                    </label>
                                    <Button type="submit" disabled={processing} className="md:field-offset">
                                        Add
                                    </Button>
                                </>
                            )}
                        </Form>
                    </Panel>
                </div>
            )}

            <div className="mt-6">
                <Panel title="Milestones">
                    <Table
                        headers={['Milestone', 'Due', 'Fee', 'Status', '']}
                        hideOnPhones={[2]}
                        empty="No milestones yet."
                    >
                        {milestones.map((milestone) => (
                            <tr key={milestone.id}>
                                <Cell>{milestone.name}</Cell>
                                <Cell>{milestone.due_on ? formatDate(milestone.due_on) : 'None'}</Cell>
                                <Cell>{Number(milestone.amount) > 0 ? formatMoney(milestone.amount) : 'None'}</Cell>
                                <Cell>
                                    <MilestoneBadge milestone={milestone} />
                                </Cell>
                                <Cell className="text-right">
                                    {can_manage && !milestone.completed_at && (
                                        <Button
                                            variant="outline"
                                            onClick={() =>
                                                router.post(
                                                    `/milestones/${milestone.id}/completion`,
                                                    {},
                                                    { preserveScroll: true },
                                                )
                                            }
                                        >
                                            {Number(milestone.amount) > 0 ? (
                                                <>
                                                    <span className="sm:hidden">Bill</span>
                                                    <span className="max-sm:hidden">Complete and bill</span>
                                                </>
                                            ) : (
                                                'Complete'
                                            )}
                                        </Button>
                                    )}
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                    {can_manage && (
                        <Form
                            action={`/projects/${project.id}/milestones`}
                            method="post"
                            resetOnSuccess
                            options={{ preserveScroll: true }}
                            className="mt-4 grid gap-3 border-t border-border pt-4 md:grid-cols-[1fr_9rem_10rem_auto] md:items-start"
                        >
                            {({ errors, processing }) => (
                                <>
                                    <Field label="New milestone" error={errors.name}>
                                        <input name="name" className={inputClass} />
                                    </Field>
                                    <Field label="Fee" error={errors.amount}>
                                        <input
                                            name="amount"
                                            inputMode="decimal"
                                            placeholder="0.00"
                                            className={inputClass}
                                        />
                                    </Field>
                                    <Field label="Due" error={errors.due_on}>
                                        <input type="date" name="due_on" className={inputClass} />
                                    </Field>
                                    <Button type="submit" disabled={processing} className="md:field-offset">
                                        Add
                                    </Button>
                                </>
                            )}
                        </Form>
                    )}
                </Panel>
            </div>
            <div className="mt-6 grid gap-6 lg:grid-cols-3">
                <div className="lg:col-span-2">
                    <Panel
                        title="Discussion"
                        description={project.portal_visible ? 'Shared with the client in the portal' : undefined}
                    >
                        <Discussion
                            comments={comments}
                            action={can_manage ? `/projects/${project.id}/comments` : undefined}
                            filesUrl={`/projects/${project.id}/files/`}
                            staff
                        />
                    </Panel>
                </div>
                <div className="space-y-6">
                    {can_manage && <PortalSettings project={project} />}
                    <Panel title={`Files (${shared.length})`}>
                        {shared.length === 0 ? (
                            <p className="text-sm text-muted-foreground">Files posted in the discussion show here.</p>
                        ) : (
                            <ul className="space-y-2">
                                {shared.map((file) => (
                                    <li key={file.id} className="flex items-center gap-2">
                                        <FileLink file={file} href={`/projects/${project.id}/files/${file.id}`} />
                                        {file.internal && <Badge>Staff only</Badge>}
                                    </li>
                                ))}
                            </ul>
                        )}
                    </Panel>
                    <Panel
                        title="Forms"
                        actions={
                            <Link
                                href={`/clients/${client.id}/forms?record=project:${project.id}`}
                                className="text-sm font-medium text-primary hover:underline"
                            >
                                Send a form
                            </Link>
                        }
                    >
                        <FormRequests
                            requests={form_requests}
                            hrefOf={(request) => `/form-requests/${request.id}`}
                            empty="No forms sent for this project."
                        />
                    </Panel>
                </div>
            </div>
        </AppLayout>
    );
}

/** What the client sees of the project in the portal. */
function PortalSettings({ project }: { project: Project }) {
    const form = useForm({
        portal_visible: project.portal_visible,
        portal_tasks: project.portal_tasks,
        portal_milestones: project.portal_milestones,
    });
    const options: { key: keyof typeof form.data; label: string; disabled?: boolean }[] = [
        { key: 'portal_visible', label: 'Show this project in the portal' },
        { key: 'portal_tasks', label: 'Tasks not marked staff only', disabled: !form.data.portal_visible },
        { key: 'portal_milestones', label: 'Milestones and their fees', disabled: !form.data.portal_visible },
    ];

    return (
        <Panel title="Client portal" description="The discussion and its shared files show whenever the project does.">
            <form
                onSubmit={(e) => {
                    e.preventDefault();
                    form.put(`/projects/${project.id}/portal`, { preserveScroll: true });
                }}
                className="space-y-2"
            >
                {options.map((option) => (
                    <label
                        key={option.key}
                        className={`flex items-center gap-2 text-sm ${option.disabled ? 'text-muted-foreground' : 'text-foreground'}`}
                    >
                        <input
                            type="checkbox"
                            checked={form.data[option.key]}
                            disabled={option.disabled}
                            onChange={(e) => form.setData(option.key, e.target.checked)}
                        />
                        {option.label}
                    </label>
                ))}
                <Button type="submit" variant="outline" disabled={form.processing || !form.isDirty} className="mt-2">
                    Save
                </Button>
            </form>
        </Panel>
    );
}
