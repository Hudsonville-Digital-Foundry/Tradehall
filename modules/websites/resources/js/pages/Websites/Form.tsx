import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Checkbox, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

interface Website {
    id: number;
    client_id: number;
    name: string;
    url: string;
    host: string | null;
    stack: string | null;
    repository_url: string | null;
    admin_url: string | null;
    expected_text: string | null;
    notes: string | null;
    monitored: boolean;
    portal_visible: boolean;
}

interface Props {
    website: Website | null;
    clients: { id: number; name: string }[];
    client_id: number | null;
}

export default function WebsiteForm({ website, clients, client_id }: Props) {
    const form = useForm({
        client_id: client_id ? String(client_id) : '',
        name: website?.name ?? '',
        url: website?.url ?? '',
        host: website?.host ?? '',
        stack: website?.stack ?? '',
        repository_url: website?.repository_url ?? '',
        admin_url: website?.admin_url ?? '',
        expected_text: website?.expected_text ?? '',
        notes: website?.notes ?? '',
        monitored: website?.monitored ?? true,
        portal_visible: website?.portal_visible ?? true,
    });
    const errors = form.errors as Record<string, string | undefined>;

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({ ...data, client_id: Number(data.client_id) }));
        if (website) {
            form.put(`/websites/${website.id}`);
        } else {
            form.post('/websites');
        }
    }

    const text = (key: 'name' | 'url' | 'host' | 'stack' | 'repository_url' | 'admin_url' | 'expected_text') => ({
        value: form.data[key],
        onChange: (event: React.ChangeEvent<HTMLInputElement>) => form.setData(key, event.target.value),
    });
    const title = website ? 'Edit website' : 'New website';

    return (
        <AppLayout title={title}>
            <PageHeader
                title={title}
                description="A site you build or look after. Keep passwords in your password manager, not here."
            />
            <form onSubmit={submit} className="space-y-6">
                <Panel title="Website">
                    <div className="grid items-start gap-4 md:grid-cols-2">
                        <Field label="Client" error={errors.client_id}>
                            <Select
                                value={form.data.client_id}
                                onChange={(event) => form.setData('client_id', event.target.value)}
                            >
                                <option value="">Choose a client</option>
                                {clients.map((client) => (
                                    <option key={client.id} value={client.id}>
                                        {client.name}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        <Field label="Name" error={errors.name}>
                            <Input placeholder="Main website" {...text('name')} />
                        </Field>
                        <Field
                            label="Address"
                            error={errors.url}
                            hint="The page to check, such as https://example.com."
                        >
                            <Input inputMode="url" placeholder="https://" {...text('url')} />
                        </Field>
                        <Field label="Hosted on" error={errors.host}>
                            <Input placeholder="Cloudflare Pages, WP Engine, SiteGround…" {...text('host')} />
                        </Field>
                        <Field label="Built with" error={errors.stack}>
                            <Input placeholder="WordPress, Astro, Squarespace…" {...text('stack')} />
                        </Field>
                        <Field label="Repository" error={errors.repository_url}>
                            <Input inputMode="url" {...text('repository_url')} />
                        </Field>
                        <Field label="Admin or dashboard link" error={errors.admin_url}>
                            <Input inputMode="url" {...text('admin_url')} />
                        </Field>
                    </div>
                    <div className="mt-4">
                        <Field label="Notes" error={errors.notes} hint="For staff only.">
                            <Textarea
                                rows={3}
                                value={form.data.notes}
                                onChange={(event) => form.setData('notes', event.target.value)}
                            />
                        </Field>
                    </div>
                </Panel>
                <Panel title="Checks and portal">
                    <div className="space-y-4">
                        <label className="flex items-start gap-3 text-sm">
                            <Checkbox
                                className="mt-0.5"
                                checked={form.data.monitored}
                                onChange={(event) => form.setData('monitored', event.target.checked)}
                            />
                            <span>
                                <span className="font-medium text-foreground">Check it every five minutes</span>
                                <span className="block text-muted-foreground">
                                    After two failed checks in a row it counts as down, and staff who manage websites
                                    get an email. Certificates get a reminder 14, 7, and 1 days before they expire.
                                </span>
                            </span>
                        </label>
                        {form.data.monitored && (
                            <div className="max-w-md">
                                <Field
                                    label="Text the page must contain"
                                    error={errors.expected_text}
                                    hint="Optional. Catches a page that answers but shows an error, such as a broken WordPress site."
                                >
                                    <Input {...text('expected_text')} />
                                </Field>
                            </div>
                        )}
                        <label className="flex items-start gap-3 text-sm">
                            <Checkbox
                                className="mt-0.5"
                                checked={form.data.portal_visible}
                                onChange={(event) => form.setData('portal_visible', event.target.checked)}
                            />
                            <span>
                                <span className="font-medium text-foreground">Show it in the client's portal</span>
                                <span className="block text-muted-foreground">
                                    They see its address, whether it's up, its uptime, and when its certificate renews.
                                </span>
                            </span>
                        </label>
                    </div>
                </Panel>
                <div className="flex justify-end">
                    <Button type="submit" disabled={form.processing}>
                        {website ? 'Save changes' : 'Add website'}
                    </Button>
                </div>
            </form>
        </AppLayout>
    );
}
