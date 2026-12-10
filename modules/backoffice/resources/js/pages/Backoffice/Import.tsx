import { useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { Button, Field, Input, PageHeader, Panel, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

const example = `Name,Account,Category,Amount,Cadence,Status,Type,Next charge
Portal droplet,DigitalOcean,hosting,18.00,monthly,running,overhead,
hudsonvilledigital.com,Cloudflare,domains,10.44,yearly,running,overhead,2027-01-09
Phone line,UniFi Talk,phone,9.99,monthly,deferred,overhead,`;

export default function CostImport({ max_rows, categories }: { max_rows: number; categories: string[] }) {
    const form = useForm({ csv: '' });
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
        form.post('/backoffice/imports');
    }

    return (
        <AppLayout title="Import costs">
            <PageHeader title="Import costs" description="Bring in your budget from a spreadsheet saved as CSV." />
            <form onSubmit={submit} className="space-y-6">
                <Panel title="File">
                    <Field label="CSV file" hint={fileName || `Up to ${max_rows} rows.`}>
                        <Input type="file" accept=".csv,text/csv" onChange={(event) => pick(event.target.files?.[0])} />
                    </Field>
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
                            The first row names the columns. Name and Amount are required. Tradehall also reads Account
                            (or Vendor), Category, Cadence (monthly, yearly, or one-time), Status (running, proposed,
                            planned, deferred, or cut), Type (overhead or pass-through), Client, Starts, Next charge (or
                            Renews), and Notes.
                        </p>
                        <p>Categories: {categories.join(', ')}.</p>
                        <p>
                            A row whose account and name match a cost you already have updates it, filling only the
                            columns the row has. Accounts are matched by name and added when new. If any row is wrong,
                            nothing is imported and every problem is listed.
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
