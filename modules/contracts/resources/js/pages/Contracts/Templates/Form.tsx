import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import type { ContractTemplate } from '../types';

export default function TemplateForm({ template }: { template: ContractTemplate | null }) {
    const form = useForm({ name: template?.name ?? '', body: template?.body ?? '' });
    const heading = template ? `Edit ${template.name}` : 'New contract template';

    function submit(event: FormEvent) {
        event.preventDefault();
        if (template) {
            form.put(`/contract-templates/${template.id}`);
        } else {
            form.post('/contract-templates');
        }
    }

    return (
        <AppLayout title={heading}>
            <PageHeader title={heading} />
            <Panel>
                <form onSubmit={submit} className="space-y-5">
                    <Field label="Name" error={form.errors.name}>
                        <input
                            value={form.data.name}
                            onChange={(e) => form.setData('name', e.target.value)}
                            className={inputClass}
                        />
                    </Field>
                    <Field
                        label="Text"
                        error={form.errors.body}
                        hint="Markdown. {client}, {business}, and {date} are filled in for each contract."
                    >
                        <textarea
                            rows={20}
                            value={form.data.body}
                            onChange={(e) => form.setData('body', e.target.value)}
                            className={`${inputClass} font-mono text-sm`}
                        />
                    </Field>
                    <div className="flex justify-end">
                        <Button type="submit" disabled={form.processing}>
                            Save template
                        </Button>
                    </div>
                </form>
            </Panel>
        </AppLayout>
    );
}
