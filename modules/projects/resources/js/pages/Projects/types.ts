export interface Project {
    id: number;
    client_id: number;
    name: string;
    description: string | null;
    status: 'active' | 'completed';
    due_on: string | null;
    client?: { id: number; name: string };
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
