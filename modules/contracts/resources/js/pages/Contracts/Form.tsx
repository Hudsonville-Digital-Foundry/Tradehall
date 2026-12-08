import { Link, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { Client, SharedProps } from '@/types';

import type { Contract, ContractTemplate } from './types';

interface Props {
    contract: Contract | null;
    clients: Client[];
    templates: ContractTemplate[];
    client_id: number | null;
    today: string;
}

export function fillTemplate(body: string, client: string, business: string, today: string): string {
    const date = new Date(`${today}T00:00:00`).toLocaleDateString('en-US', {
        month: 'long',
        day: 'numeric',
        year: 'numeric',
    });

    return body.replaceAll('{client}', client).replaceAll('{business}', business).replaceAll('{date}', date);
}

export default function ContractForm({ contract, clients, templates, client_id, today }: Props) {
    const { brand } = usePage<SharedProps>().props;
    const form = useForm({
        client_id: client_id ? String(client_id) : '',
        title: contract?.title ?? '',
        body: contract?.body ?? '',
        send: false,
    });
    const editing = contract !== null;
    const heading = editing ? `Edit ${contract.number}` : 'New contract';

    function applyTemplate(id: string) {
        const template = templates.find((t) => String(t.id) === id);
        if (!template) {
            return;
        }
        const client = clients.find((c) => String(c.id) === form.data.client_id)?.name ?? '{client}';
        form.setData((data) => ({
            ...data,
            title: data.title || template.name,
            body: fillTemplate(template.body, client, brand.name, today),
        }));
    }

    function submit(send: boolean) {
        return (event?: FormEvent) => {
            event?.preventDefault();
            form.transform((data) => ({ ...data, client_id: Number(data.client_id), send }));
            if (editing) {
                form.put(`/contracts/${contract.id}`);
            } else {
                form.post('/contracts');
            }
        };
    }

    return (
        <AppLayout title={heading}>
            <PageHeader
                title={heading}
                description="Write in Markdown. Once sent, the text is locked and the client signs it in the portal."
            />
            <Panel>
                <form onSubmit={submit(false)} className="space-y-5">
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
                        <Field label="Client" error={form.errors.client_id}>
                            <select
                                value={form.data.client_id}
                                onChange={(e) => form.setData('client_id', e.target.value)}
                                className={inputClass}
                            >
                                <option value="">Choose a client</option>
                                {clients.map((client) => (
                                    <option key={client.id} value={client.id}>
                                        {client.name}
                                    </option>
                                ))}
                            </select>
                        </Field>
                        <Field label="Title" error={form.errors.title}>
                            <input
                                value={form.data.title}
                                onChange={(e) => form.setData('title', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                        {templates.length > 0 && (
                            <Field label="Start from a template" hint="Replaces the text below.">
                                <select value="" onChange={(e) => applyTemplate(e.target.value)} className={inputClass}>
                                    <option value="">Choose a template</option>
                                    {templates.map((template) => (
                                        <option key={template.id} value={template.id}>
                                            {template.name}
                                        </option>
                                    ))}
                                </select>
                            </Field>
                        )}
                    </div>

                    <Field
                        label="Contract"
                        error={form.errors.body}
                        hint="Markdown: ## for headings, - for lists, **bold**."
                    >
                        <textarea
                            rows={18}
                            value={form.data.body}
                            onChange={(e) => form.setData('body', e.target.value)}
                            className={`${inputClass} font-mono text-sm`}
                        />
                    </Field>

                    <div className="flex flex-wrap items-center justify-between gap-2">
                        {templates.length === 0 ? (
                            <Link href="/contract-templates/create" className="text-sm text-primary hover:underline">
                                Save reusable text as a template
                            </Link>
                        ) : (
                            <span />
                        )}
                        <div className="flex gap-2">
                            <Button type="submit" variant="outline" disabled={form.processing}>
                                Save draft
                            </Button>
                            <Button type="button" onClick={submit(true)} disabled={form.processing}>
                                Send for signature
                            </Button>
                        </div>
                    </div>
                </form>
            </Panel>
        </AppLayout>
    );
}
