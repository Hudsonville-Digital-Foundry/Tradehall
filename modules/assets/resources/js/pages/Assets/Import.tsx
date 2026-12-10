import { useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { Button, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

interface Props {
    clients: { id: number; name: string }[];
    client_id: number | null;
    max_rows: number;
}

const example = `Name,Type,Site,Manufacturer,Model,Serial,Assigned to,Purchased,Warranty ends
FRONT-PC,Desktop,Main office,Dell,OptiPlex 7010,5XK2Q73,Front desk,2024-03-04,2027-03-04
Office switch,Switch,Main office,Ubiquiti,USW Pro 24 PoE,F4E2C6A1B2C3,,2023-11-20,`;

export default function AssetImport({ clients, client_id, max_rows }: Props) {
    const form = useForm({ client_id: client_id ? String(client_id) : '', csv: '' });
    const [fileName, setFileName] = useState('');
    const errors = form.errors as Record<string, string | undefined>;

    function pick(file: File | undefined) {
        if (!file) {
            return;
        }
        setFileName(file.name);
        void file.text().then((text) => form.setData('csv', text));
    }

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({ ...data, client_id: Number(data.client_id) }));
        form.post('/assets/imports');
    }

    return (
        <AppLayout title="Import assets">
            <PageHeader
                title="Import assets"
                description="Bring in a client's equipment from a spreadsheet saved as CSV, or another tool's export."
            />
            <form onSubmit={submit} className="space-y-6">
                <Panel title="File">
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
                        <Field label="CSV file" hint={fileName || `Up to ${max_rows} rows.`}>
                            <Input
                                type="file"
                                accept=".csv,text/csv"
                                onChange={(event) => pick(event.target.files?.[0])}
                            />
                        </Field>
                    </div>
                    <div className="mt-4">
                        <Field label="Or paste the rows">
                            <Textarea
                                rows={10}
                                className="font-mono text-xs"
                                placeholder={example}
                                value={form.data.csv}
                                onChange={(event) => form.setData('csv', event.target.value)}
                            />
                        </Field>
                        {errors.csv && (
                            <p className="mt-2 text-sm whitespace-pre-line text-destructive">{errors.csv}</p>
                        )}
                    </div>
                    <div className="mt-4 space-y-2 text-sm text-muted-foreground">
                        <p>
                            The first row names the columns. Only Name is required. Tradehall also reads Type, Status,
                            Site, Manufacturer, Model, Serial, Assigned to, Purchased, Warranty ends, IP address, and
                            Notes, and common names for them, such as Service tag or Location.
                        </p>
                        <p>
                            A row whose serial matches one of the client's assets updates it, filling only the columns
                            the row has. Sites are matched by name and added when new. If any row is wrong, nothing is
                            imported and every problem is listed.
                        </p>
                    </div>
                </Panel>
                <div className="flex justify-end">
                    <Button type="submit" disabled={form.processing || form.data.csv.trim() === ''}>
                        Import
                    </Button>
                </div>
            </form>
        </AppLayout>
    );
}
