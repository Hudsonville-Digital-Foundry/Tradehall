import { Link } from '@inertiajs/react';

import { Badge, ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import { RequestBadge } from './RequestBadge';
import type { FormRequest, IntakeForm } from './types';

interface Props {
    forms: IntakeForm[];
    requests: FormRequest[];
    status: string;
    can_manage: boolean;
}

const filters = [
    { value: '', label: 'All' },
    { value: 'submitted', label: 'Answered' },
    { value: 'open', label: 'Waiting on clients' },
];

export default function FormsIndex({ forms, requests, status, can_manage }: Props) {
    return (
        <AppLayout title="Forms">
            <PageHeader
                title="Forms"
                description="Intake forms clients fill in from the portal. Send one from a client's Forms tab or a project."
                actions={can_manage && <ButtonLink href="/forms/create">New form</ButtonLink>}
            />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <div className="lg:col-span-2">
                    <Panel
                        title="Sent forms"
                        actions={
                            <div className="flex gap-3 text-sm">
                                {filters.map((filter) => (
                                    <Link
                                        key={filter.value}
                                        href={filter.value ? `/forms?status=${filter.value}` : '/forms'}
                                        className={
                                            status === filter.value
                                                ? 'font-medium text-foreground'
                                                : 'text-muted-foreground hover:text-foreground'
                                        }
                                    >
                                        {filter.label}
                                    </Link>
                                ))}
                            </div>
                        }
                    >
                        <Table
                            headers={['Form', 'Client', 'Updated', 'Status']}
                            hideOnPhones={[3]}
                            empty="No forms sent yet."
                        >
                            {requests.map((request) => (
                                <tr key={request.id}>
                                    <Cell>
                                        <Link
                                            href={`/form-requests/${request.id}`}
                                            className="font-medium text-primary hover:underline"
                                        >
                                            {request.title}
                                        </Link>
                                    </Cell>
                                    <Cell>{request.client?.name}</Cell>
                                    <Cell>{formatDate(request.submitted_at ?? request.updated_at)}</Cell>
                                    <Cell>
                                        <RequestBadge request={request} />
                                    </Cell>
                                </tr>
                            ))}
                        </Table>
                    </Panel>
                </div>
                <Panel title="Your forms">
                    {forms.length === 0 ? (
                        <p className="text-sm text-muted-foreground">
                            No forms yet.{can_manage && ' Start from a template or build your own.'}
                        </p>
                    ) : (
                        <ul className="divide-y divide-border">
                            {forms.map((form) => (
                                <li key={form.id} className="py-2">
                                    <div className="flex items-center justify-between gap-2">
                                        {can_manage ? (
                                            <Link
                                                href={`/forms/${form.id}/edit`}
                                                className="font-medium text-primary hover:underline"
                                            >
                                                {form.name}
                                            </Link>
                                        ) : (
                                            <span className="font-medium">{form.name}</span>
                                        )}
                                        <span className="text-xs text-muted-foreground">
                                            {form.questions.filter((q) => q.type !== 'section').length} questions
                                        </span>
                                    </div>
                                    <div className="mt-1 flex flex-wrap gap-1">
                                        {form.clients_can_start && <Badge variant="info">Clients can start it</Badge>}
                                        {form.creates && <Badge variant="secondary">Creates a {form.creates}</Badge>}
                                    </div>
                                </li>
                            ))}
                        </ul>
                    )}
                </Panel>
            </div>
        </AppLayout>
    );
}
