import { Link, router } from '@inertiajs/react';

import Markdown from '@/components/Markdown';
import { Button, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatDateTime } from '@/lib/format';
import type { Client } from '@/types';

import Answers from './Answers';
import { RequestBadge } from './RequestBadge';
import { type AttachedRecord, type FormRequest, type Question, answeredCount } from './types';

interface Props {
    request: FormRequest;
    /** The message to the client, rendered from Markdown. */
    message_html: string;
    questions: Question[];
    client: Client;
    record: AttachedRecord | null;
    people: { requested_by?: string; submitted_by?: string };
    can_send: boolean;
}

export default function FormRequestShow({ request, message_html, questions, client, record, people, can_send }: Props) {
    const [answered, asked] = answeredCount(questions, request.answers);

    return (
        <AppLayout title={request.title}>
            <PageHeader
                title={request.title}
                description={
                    <>
                        <Link href={`/clients/${client.id}/forms`} className="hover:underline">
                            {client.name}
                        </Link>
                        {record && (
                            <>
                                {' · '}
                                <Link href={record.href} className="hover:underline">
                                    {record.title}
                                </Link>
                            </>
                        )}
                    </>
                }
                actions={
                    <div className="flex items-center gap-3">
                        <RequestBadge request={request} />
                        {can_send && request.status === 'submitted' && (
                            <Button
                                variant="outline"
                                onClick={() => router.post(`/form-requests/${request.id}/reopening`)}
                            >
                                Reopen for changes
                            </Button>
                        )}
                    </div>
                }
            />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <div className="lg:col-span-2">
                    <Panel
                        title={request.status === 'submitted' ? 'Answers' : 'Answers so far'}
                        description={`${answered} of ${asked} questions answered`}
                    >
                        <Answers
                            questions={questions}
                            answers={request.answers}
                            filesUrl={`/form-requests/${request.id}/files/`}
                        />
                    </Panel>
                </div>
                <div className="space-y-6">
                    <Panel title="Details">
                        <dl className="space-y-2 text-sm">
                            <Detail label="Sent">
                                {people.requested_by
                                    ? `${formatDate(request.created_at)} by ${people.requested_by}`
                                    : `Started by the client ${formatDate(request.created_at)}`}
                            </Detail>
                            {request.due_on && <Detail label="Due">{formatDate(request.due_on)}</Detail>}
                            {request.submitted_at && (
                                <Detail label="Answered">
                                    {formatDateTime(request.submitted_at)}
                                    {people.submitted_by && ` by ${people.submitted_by}`}
                                </Detail>
                            )}
                        </dl>
                        {message_html && (
                            <div className="mt-4 border-t border-border pt-3 text-sm">
                                <p className="mb-1 font-medium text-muted-foreground">Message to the client</p>
                                <Markdown html={message_html} />
                            </div>
                        )}
                    </Panel>
                    {can_send && (
                        <Button
                            variant="outline"
                            className="text-destructive"
                            onClick={() => {
                                if (window.confirm('Delete this request and its answers?')) {
                                    router.delete(`/form-requests/${request.id}`);
                                }
                            }}
                        >
                            Delete request
                        </Button>
                    )}
                </div>
            </div>
        </AppLayout>
    );
}

function Detail({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div className="flex justify-between gap-3">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="text-right text-foreground">{children}</dd>
        </div>
    );
}
