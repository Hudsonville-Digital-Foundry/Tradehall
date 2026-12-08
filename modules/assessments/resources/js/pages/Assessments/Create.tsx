import { useForm } from '@inertiajs/react';
import { useState } from 'react';

import { Button, ButtonLink, Field, Input, PageHeader, Panel, Select } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

interface Props {
    templates: { id: number; name: string; description: string | null; items: number }[];
    leads: { id: number; company: string; stage: string; stage_label: string }[];
    clients: { id: number; name: string }[];
    today: string;
    lead_id: number | null;
    client_id: number | null;
}

export default function AssessmentCreate({ templates, leads, clients, today, lead_id, client_id }: Props) {
    const [forClient, setForClient] = useState(client_id !== null && lead_id === null);
    const form = useForm({
        template_id: templates[0]?.id ?? '',
        lead_id: (lead_id ?? (client_id === null ? leads[0]?.id : null) ?? null) as number | null,
        client_id: client_id as number | null,
        performed_on: today,
    });
    const submit = (event: React.FormEvent) => {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            lead_id: forClient ? null : data.lead_id,
            client_id: forClient ? data.client_id : null,
        }));
        form.post('/checkups');
    };

    if (templates.length === 0) {
        return (
            <AppLayout title="Start a checkup">
                <PageHeader title="Start a checkup" />
                <Panel>
                    <p className="text-sm text-muted-foreground">
                        There's no checklist to run. Add one under Settings, or turn one back on.
                    </p>
                    <ButtonLink className="mt-4" href="/settings/checkups">
                        Checkup checklists
                    </ButtonLink>
                </Panel>
            </AppLayout>
        );
    }

    return (
        <AppLayout title="Start a checkup">
            <PageHeader title="Start a checkup" description="Pick who it's for and the checklist to run." />
            <Panel className="max-w-xl">
                <form className="space-y-4" onSubmit={submit}>
                    <div className="flex gap-2" role="radiogroup" aria-label="For">
                        {[
                            { value: false, label: 'A lead' },
                            { value: true, label: 'A client' },
                        ].map((option) => (
                            <button
                                key={option.label}
                                type="button"
                                role="radio"
                                aria-checked={forClient === option.value}
                                onClick={() => setForClient(option.value)}
                                className={`min-h-11 flex-1 rounded-md border px-3 text-sm ${
                                    forClient === option.value
                                        ? 'border-primary bg-primary text-primary-foreground'
                                        : 'border-border bg-card text-foreground hover:bg-accent'
                                }`}
                            >
                                {option.label}
                            </button>
                        ))}
                    </div>
                    {forClient ? (
                        <Field label="Client" error={form.errors.client_id}>
                            <Select
                                value={form.data.client_id ?? ''}
                                onChange={(event) =>
                                    form.setData('client_id', event.target.value ? Number(event.target.value) : null)
                                }
                            >
                                <option value="">Pick a client</option>
                                {clients.map((client) => (
                                    <option key={client.id} value={client.id}>
                                        {client.name}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                    ) : (
                        <Field
                            label="Lead"
                            error={form.errors.lead_id}
                            hint="Finishing the checkup moves the lead to Checkup done."
                        >
                            <Select
                                value={form.data.lead_id ?? ''}
                                onChange={(event) =>
                                    form.setData('lead_id', event.target.value ? Number(event.target.value) : null)
                                }
                            >
                                <option value="">Pick a lead</option>
                                {leads.map((lead) => (
                                    <option key={lead.id} value={lead.id}>
                                        {lead.company} ({lead.stage_label})
                                    </option>
                                ))}
                            </Select>
                        </Field>
                    )}
                    <Field label="Checklist" error={form.errors.template_id}>
                        <Select
                            value={form.data.template_id}
                            onChange={(event) => form.setData('template_id', Number(event.target.value))}
                        >
                            {templates.map((template) => (
                                <option key={template.id} value={template.id}>
                                    {template.name} ({template.items} questions)
                                </option>
                            ))}
                        </Select>
                    </Field>
                    <Field label="Date" error={form.errors.performed_on}>
                        <Input
                            type="date"
                            className="w-48"
                            value={form.data.performed_on}
                            onChange={(event) => form.setData('performed_on', event.target.value)}
                        />
                    </Field>
                    <Button type="submit" disabled={form.processing}>
                        Start checkup
                    </Button>
                </form>
            </Panel>
        </AppLayout>
    );
}
