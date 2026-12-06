import { Form } from '@inertiajs/react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { Client } from '@/types';

export default function ProjectsCreate({ clients, client_id }: { clients: Client[]; client_id: number | null }) {
    return (
        <AppLayout title="New project">
            <PageHeader title="New project" />
            <Panel>
                <Form action="/projects" method="post" className="space-y-4">
                    {({ errors, processing }) => (
                        <>
                            <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
                                <Field label="Client" error={errors.client_id}>
                                    <select name="client_id" defaultValue={client_id ?? ''} className={inputClass}>
                                        <option value="">Choose a client</option>
                                        {clients.map((client) => (
                                            <option key={client.id} value={client.id}>
                                                {client.name}
                                            </option>
                                        ))}
                                    </select>
                                </Field>
                                <Field label="Name" error={errors.name}>
                                    <input name="name" className={inputClass} />
                                </Field>
                                <Field label="Due (optional)" error={errors.due_on}>
                                    <input type="date" name="due_on" className={inputClass} />
                                </Field>
                            </div>
                            <Field label="Description" error={errors.description}>
                                <textarea name="description" rows={3} className={inputClass} />
                            </Field>
                            <Button type="submit" disabled={processing}>
                                Create project
                            </Button>
                        </>
                    )}
                </Form>
            </Panel>
        </AppLayout>
    );
}
