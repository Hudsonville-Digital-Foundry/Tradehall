import { Link, router } from '@inertiajs/react';

import BrandName, { useBrandName } from '@/components/BrandName';
import { Button, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import { RequestBadge } from '../RequestBadge';
import { type FormRequest, type IntakeForm, answeredCount } from '../types';

export default function PortalForms({ requests, startable }: { requests: FormRequest[]; startable: IntakeForm[] }) {
    const waiting = requests.filter((request) => request.status === 'open');
    const sent = requests.filter((request) => request.status === 'submitted');
    const brandName = useBrandName(requests);

    return (
        <AppLayout title="Forms">
            <PageHeader title="Forms" description="Questions we need answered, and requests you can send us." />
            <div className="max-w-3xl space-y-6">
                <Panel title="To fill in">
                    {waiting.length === 0 ? (
                        <p className="text-sm text-muted-foreground">Nothing waiting on you.</p>
                    ) : (
                        <ul className="divide-y divide-border">
                            {waiting.map((request) => {
                                const [answered, asked] = answeredCount(request.questions, request.answers);
                                return (
                                    <li
                                        key={request.id}
                                        className="flex flex-wrap items-center justify-between gap-3 py-3"
                                    >
                                        <div className="min-w-0">
                                            <Link
                                                href={`/portal/forms/${request.id}`}
                                                className="font-medium text-primary hover:underline"
                                            >
                                                {request.title}
                                            </Link>
                                            <BrandName name={brandName(request.client_id)} />
                                            <p className="text-xs text-muted-foreground">
                                                {answered > 0
                                                    ? `${answered} of ${asked} answered`
                                                    : `${asked} questions`}
                                                {request.due_on && ` · due ${formatDate(request.due_on)}`}
                                            </p>
                                        </div>
                                        <Button
                                            variant="outline"
                                            onClick={() => router.visit(`/portal/forms/${request.id}`)}
                                        >
                                            {answered > 0 ? 'Continue' : 'Start'}
                                        </Button>
                                    </li>
                                );
                            })}
                        </ul>
                    )}
                </Panel>
                {startable.length > 0 && (
                    <Panel title="Send us a request">
                        <ul className="divide-y divide-border">
                            {startable.map((form) => (
                                <li key={form.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
                                    <div className="min-w-0">
                                        <p className="font-medium text-foreground">{form.name}</p>
                                        {form.description && (
                                            <p className="text-sm text-muted-foreground">{form.description}</p>
                                        )}
                                    </div>
                                    <Button onClick={() => router.post('/portal/form-starts', { form_id: form.id })}>
                                        Start
                                    </Button>
                                </li>
                            ))}
                        </ul>
                    </Panel>
                )}
                {sent.length > 0 && (
                    <Panel title="Sent">
                        <ul className="divide-y divide-border">
                            {sent.map((request) => (
                                <li key={request.id} className="flex items-center justify-between gap-3 py-2 text-sm">
                                    <span>
                                        <Link
                                            href={`/portal/forms/${request.id}`}
                                            className="text-primary hover:underline"
                                        >
                                            {request.title}
                                        </Link>
                                        <BrandName name={brandName(request.client_id)} />
                                    </span>
                                    <span className="flex items-center gap-2 text-xs text-muted-foreground">
                                        {request.submitted_at && formatDate(request.submitted_at)}
                                        <RequestBadge request={request} />
                                    </span>
                                </li>
                            ))}
                        </ul>
                    </Panel>
                )}
            </div>
        </AppLayout>
    );
}
