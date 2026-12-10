import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import { ChangeBadge, type ChangeRow } from './shared';

interface WebsiteOption {
    id: number;
    name: string;
    url: string;
}

function initialWebsite(websites: WebsiteOption[]): string {
    const asked = new URLSearchParams(window.location.search).get('website');
    if (asked && websites.some((website) => String(website.id) === asked)) {
        return asked;
    }

    return websites.length === 1 ? String(websites[0].id) : '';
}

export default function PortalChanges({ changes, websites }: { changes: ChangeRow[]; websites: WebsiteOption[] }) {
    const form = useForm({
        website_id: initialWebsite(websites),
        title: '',
        details: '',
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            website_id: Number(data.website_id),
        }));
        form.post('/portal/website-changes');
    }

    return (
        <AppLayout title="Website changes">
            <PageHeader
                title="Website changes"
                description="Ask for a change to one of your websites. We'll let you know whether it fits your plan's hours or needs a quote, and send you a preview to approve before anything goes live."
            />
            <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_24rem]">
                <Panel title="Your requests">
                    {changes.length === 0 ? (
                        <p className="py-6 text-center text-sm text-muted-foreground">No requests yet.</p>
                    ) : (
                        <ul className="divide-y divide-border">
                            {changes.map((change) => (
                                <li
                                    key={change.id}
                                    className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0"
                                >
                                    <div className="min-w-0">
                                        <Link
                                            href={`/portal/website-changes/${change.id}`}
                                            className="font-medium text-foreground hover:text-primary hover:underline"
                                        >
                                            {change.title}
                                        </Link>
                                        <div className="text-xs text-muted-foreground">
                                            {change.website?.name} · asked {formatDate(change.created_at)}
                                        </div>
                                    </div>
                                    <ChangeBadge status={change.status} forClient />
                                </li>
                            ))}
                        </ul>
                    )}
                </Panel>
                {websites.length > 0 && (
                    <Panel title="Ask for a change">
                        <form onSubmit={submit} className="space-y-4">
                            {websites.length > 1 && (
                                <Field label="Website" error={form.errors.website_id}>
                                    <select
                                        value={form.data.website_id}
                                        onChange={(e) => form.setData('website_id', e.target.value)}
                                        className={inputClass}
                                    >
                                        <option value="">Choose a website</option>
                                        {websites.map((website) => (
                                            <option key={website.id} value={website.id}>
                                                {website.name}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                            )}
                            <Field label="What would you like changed?" error={form.errors.title}>
                                <input
                                    value={form.data.title}
                                    onChange={(e) => form.setData('title', e.target.value)}
                                    placeholder="Update our holiday hours"
                                    className={inputClass}
                                />
                            </Field>
                            <Field
                                label="Details"
                                error={form.errors.details}
                                hint="Which page, what it should say, and any deadline."
                            >
                                <textarea
                                    rows={5}
                                    value={form.data.details}
                                    onChange={(e) => form.setData('details', e.target.value)}
                                    className={inputClass}
                                />
                            </Field>
                            <Button type="submit" disabled={form.processing}>
                                Send request
                            </Button>
                        </form>
                    </Panel>
                )}
            </div>
        </AppLayout>
    );
}
