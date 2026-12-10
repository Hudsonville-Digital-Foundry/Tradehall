import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

interface WebsiteOption {
    id: number;
    name: string;
    url: string;
    client: string;
}

export default function ChangesCreate({
    websites,
    website_id,
}: {
    websites: WebsiteOption[];
    website_id: number | null;
}) {
    const form = useForm({
        website_id: website_id ? String(website_id) : '',
        title: '',
        details: '',
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            website_id: Number(data.website_id),
        }));
        form.post('/website-changes');
    }

    return (
        <AppLayout title="New change request">
            <PageHeader
                title="New change request"
                description="Take down a change a client asked for by phone or email. They can follow it and approve the preview in their portal."
            />
            <Panel className="max-w-2xl">
                <form onSubmit={submit} className="space-y-4">
                    <Field label="Website" error={form.errors.website_id}>
                        <select
                            value={form.data.website_id}
                            onChange={(e) => form.setData('website_id', e.target.value)}
                            className={inputClass}
                        >
                            <option value="">Choose a website</option>
                            {websites.map((website) => (
                                <option key={website.id} value={website.id}>
                                    {website.name} ({website.client})
                                </option>
                            ))}
                        </select>
                    </Field>
                    <Field label="What's the change?" error={form.errors.title}>
                        <input
                            value={form.data.title}
                            onChange={(e) => form.setData('title', e.target.value)}
                            placeholder="Add holiday hours banner"
                            className={inputClass}
                        />
                    </Field>
                    <Field
                        label="Details"
                        error={form.errors.details}
                        hint="In the client's words where you can. Markdown works."
                    >
                        <textarea
                            rows={6}
                            value={form.data.details}
                            onChange={(e) => form.setData('details', e.target.value)}
                            className={inputClass}
                        />
                    </Field>
                    <Button type="submit" disabled={form.processing}>
                        Add request
                    </Button>
                </form>
            </Panel>
        </AppLayout>
    );
}
