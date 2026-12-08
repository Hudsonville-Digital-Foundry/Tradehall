export interface Project {
    id: number;
    client_id: number;
    name: string;
    description: string | null;
    status: 'active' | 'completed';
    due_on: string | null;
    portal_visible: boolean;
    portal_tasks: boolean;
    portal_milestones: boolean;
    client?: { id: number; name: string };
}

export interface ProjectFile {
    id: number;
    comment_id: number;
    name: string;
    content_type: string;
    size: number;
    internal: boolean;
    created_at: string;
}

export interface Comment {
    id: number;
    body: string;
    /** The body rendered from Markdown. */
    body_html?: string;
    internal: boolean;
    created_at: string;
    user: { id: number; name: string; client_id: number | null };
    files?: ProjectFile[];
}

/** A form sent for a project, as the forms module lists it. */
export interface ProjectFormRequest {
    id: number;
    title: string;
    status: 'open' | 'submitted';
    due_on: string | null;
    submitted_at: string | null;
}

export interface Task {
    id: number;
    title: string;
    status: 'todo' | 'doing' | 'done';
    due_on: string | null;
    visible_to_client: boolean;
    assignee?: { id: number; name: string } | null;
}

export interface Milestone {
    id: number;
    name: string;
    amount: string;
    due_on: string | null;
    completed_at: string | null;
    billable_item_id: number | null;
    paid_at: string | null;
}

export const columns: { status: Task['status']; label: string }[] = [
    { status: 'todo', label: 'To do' },
    { status: 'doing', label: 'In progress' },
    { status: 'done', label: 'Done' },
];

export function progress(tasks: Task[]): number {
    return tasks.length === 0
        ? 0
        : Math.round((tasks.filter((task) => task.status === 'done').length / tasks.length) * 100);
}
